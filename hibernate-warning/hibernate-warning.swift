// AI-generated. See PROMPT.md for the prompts and model used.

import AppKit
import IOKit.ps
import ServiceManagement

let pollSeconds = 10.0
let testSeconds = 10.0
let ticksPerSound = 6
let percentChoices = [2, 3, 5, 10]
let boxSize = NSSize(width: 640, height: 260)

struct Battery: Equatable {
    let percent: Int
    let pluggedIn: Bool
}

func parseBattery(_ source: [String: Any]) -> Battery? {
    guard source[kIOPSTypeKey] as? String == kIOPSInternalBatteryType,
        let current = source[kIOPSCurrentCapacityKey] as? Int,
        let maximum = source[kIOPSMaxCapacityKey] as? Int, maximum > 0,
        let state = source[kIOPSPowerSourceStateKey] as? String
    else { return nil }
    return Battery(percent: current * 100 / maximum, pluggedIn: state != kIOPSBatteryPowerValue)
}

func readBattery() -> Battery? {
    guard let info = IOPSCopyPowerSourcesInfo()?.takeRetainedValue(),
        let sources = IOPSCopyPowerSourcesList(info)?.takeRetainedValue() as? [CFTypeRef]
    else { return nil }
    return sources.lazy
        .compactMap { IOPSGetPowerSourceDescription(info, $0)?.takeUnretainedValue() as? [String: Any] }
        .compactMap(parseBattery)
        .first
}

func warningText(_ battery: Battery?, threshold: Int) -> String? {
    guard let battery, !battery.pluggedIn, battery.percent <= threshold else { return nil }
    let when =
        switch battery.percent {
        case ...1: "any moment now"
        case 2: "in about 2-3 minutes"
        default: "soon"
        }
    return "Battery at \(battery.percent)%.\nYour Mac will hibernate \(when).\nSave your work."
}

@MainActor
func makeLabel(_ text: String, size: CGFloat, color: NSColor, frame: NSRect) -> NSTextField {
    let label = NSTextField(wrappingLabelWithString: text)
    label.frame = frame
    label.alignment = .center
    label.font = .boldSystemFont(ofSize: size)
    label.textColor = color
    label.isSelectable = false
    return label
}

@MainActor
func showBox(on screen: NSScreen, text: String) -> NSPanel {
    let origin = NSPoint(
        x: screen.frame.midX - boxSize.width / 2, y: screen.frame.midY - boxSize.height / 2)
    // Non-activating: the box must not steal the keyboard while you are saving work.
    let panel = NSPanel(
        contentRect: NSRect(origin: origin, size: boxSize),
        styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    panel.isReleasedWhenClosed = false
    panel.hidesOnDeactivate = false
    panel.isMovableByWindowBackground = true
    panel.level = .screenSaver
    panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary]
    panel.isOpaque = false
    panel.backgroundColor = .clear

    let background = NSBox(frame: NSRect(origin: .zero, size: boxSize))
    background.boxType = .custom
    background.borderWidth = 0
    background.cornerRadius = 24
    background.fillColor = NSColor(srgbRed: 0.11, green: 0.11, blue: 0.12, alpha: 1)
    let width = boxSize.width - 60
    [
        background,
        makeLabel(
            "Plug in now!", size: 48, color: .systemOrange,
            frame: NSRect(x: 30, y: 150, width: width, height: 70)),
        makeLabel(text, size: 22, color: .white, frame: NSRect(x: 30, y: 45, width: width, height: 80)),
    ].forEach { panel.contentView?.addSubview($0) }
    panel.orderFrontRegardless()
    return panel
}

@MainActor
func playSound() {
    guard let sound = NSSound(named: "Sosumi") else { return NSSound.beep() }
    // Only the first 0.3s of the sound is audible, so four quick hits fill about 2 seconds.
    [0, 0.55, 1.1, 1.65].forEach { delay in
        DispatchQueue.main.asyncAfter(deadline: .now() + delay) {
            sound.stop()
            sound.play()
        }
    }
}

@MainActor
final class Warning {
    private var text: String?
    private var frames: [NSRect] = []
    private var panels: [NSPanel] = []
    private var ticksShown = 0
    private let play: () -> Void

    init(play: @escaping () -> Void) {
        self.play = play
    }

    var isShowing: Bool { !panels.isEmpty }

    func tick(_ newText: String?) {
        if newText != nil && ticksShown % ticksPerSound == 0 { play() }
        ticksShown = newText == nil ? 0 : ticksShown + 1
        refresh(newText)
    }

    func refresh(_ newText: String?) {
        let newFrames = NSScreen.screens.map(\.frame)
        guard newText != text || (newText != nil && newFrames != frames) else { return }
        panels.forEach { $0.close() }
        panels = newText.map { text in NSScreen.screens.map { showBox(on: $0, text: text) } } ?? []
        (text, frames) = (newText, newFrames)
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let defaults = UserDefaults.standard
    private let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
    private var testUntil = Date.distantPast
    private lazy var warning = Warning { [defaults] in
        if defaults.bool(forKey: "sound") { playSound() }
    }

    private var threshold: Int { defaults.integer(forKey: "percent") }
    private var realText: String? { warningText(readBattery(), threshold: threshold) }

    func applicationDidFinishLaunching(_ notification: Notification) {
        defaults.register(defaults: ["percent": 2, "sound": true])
        statusItem.button?.image = NSImage(
            systemSymbolName: "battery.25percent", accessibilityDescription: "Hibernate Warning")
        let menu = NSMenu()
        menu.autoenablesItems = false
        menu.delegate = self
        statusItem.menu = menu
        startAtLoginOnFirstLaunch()
        let timer = Timer(timeInterval: pollSeconds, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.tick() }
        }
        // .common keeps the timer firing while the menu is open.
        RunLoop.main.add(timer, forMode: .common)
        tick()
    }

    private func currentText() -> String? {
        if let realText { return realText }
        let sample = Battery(percent: threshold, pluggedIn: false)
        return testUntil > .now ? warningText(sample, threshold: threshold) : nil
    }

    private func tick() {
        warning.tick(currentText())
    }

    private func startAtLoginOnFirstLaunch() {
        // Run from the DMG or Downloads, the login item would point at a path that goes away.
        guard Bundle.main.bundlePath.contains("/Applications/"), !defaults.bool(forKey: "launchedBefore")
        else { return }
        defaults.set(true, forKey: "launchedBefore")
        do { try SMAppService.mainApp.register() } catch { NSLog("login item: \(error)") }
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        // The warning must not be dismissable, so everything that could hide it is off while it shows.
        let locked = realText != nil
        menu.removeAllItems()
        menu.addItem(withTitle: "Warn at", action: nil, keyEquivalent: "").isEnabled = false
        percentChoices.forEach { percent in
            let item = add("\(percent)% battery", #selector(setPercent), to: menu, enabled: !locked)
            item.tag = percent
            item.indentationLevel = 1
            item.state = percent == threshold ? .on : .off
        }
        menu.addItem(.separator())
        add("Play sound", #selector(toggleSound), to: menu).state = defaults.bool(forKey: "sound") ? .on : .off
        add("Start at login", #selector(toggleLogin), to: menu).state =
            SMAppService.mainApp.status == .enabled ? .on : .off
        add("Test for \(Int(testSeconds)) seconds", #selector(test), to: menu, enabled: !warning.isShowing)
        menu.addItem(.separator())
        add("Quit", #selector(quit), to: menu, enabled: !locked)
    }

    @discardableResult
    private func add(_ title: String, _ action: Selector, to menu: NSMenu, enabled: Bool = true) -> NSMenuItem {
        let item = menu.addItem(withTitle: title, action: action, keyEquivalent: "")
        item.target = self
        item.isEnabled = enabled
        return item
    }

    @objc private func setPercent(_ item: NSMenuItem) {
        defaults.set(item.tag, forKey: "percent")
        warning.refresh(currentText())
    }

    @objc private func toggleSound() {
        defaults.set(!defaults.bool(forKey: "sound"), forKey: "sound")
    }

    @objc private func toggleLogin() {
        do {
            if SMAppService.mainApp.status == .enabled {
                try SMAppService.mainApp.unregister()
            } else {
                try SMAppService.mainApp.register()
            }
        } catch {
            NSAlert(error: error).runModal()
        }
        if SMAppService.mainApp.status == .requiresApproval { SMAppService.openSystemSettingsLoginItems() }
    }

    @objc private func test() {
        testUntil = .now + testSeconds
        tick()
        DispatchQueue.main.asyncAfter(deadline: .now() + testSeconds + 0.1) { [self] in
            warning.refresh(currentText())
        }
    }

    @objc private func quit() {
        NSApp.terminate(nil)
    }
}

@main
struct HibernateWarning {
    @MainActor
    static func main() {
        let app = NSApplication.shared
        let delegate = AppDelegate()
        app.delegate = delegate
        app.setActivationPolicy(.accessory)
        withExtendedLifetime(delegate) { app.run() }
    }
}
