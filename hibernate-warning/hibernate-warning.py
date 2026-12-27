# AI-generated. See PROMPT.md for the prompts and model used.
# /// script
# requires-python = ">=3.11"
# dependencies = ["pyobjc-framework-Cocoa"]
# ///
"""Show a box you cannot close, mid-screen, shortly before a Mac on low battery hibernates."""

from __future__ import annotations

import argparse
import os
import plistlib
import re
import shutil
import subprocess
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

import AppKit
from PyObjCTools import AppHelper

LABEL = "io.vibetools.hibernate-warning"
PLIST_PATH = Path.home() / "Library" / "LaunchAgents" / f"{LABEL}.plist"
LOG_PATH = Path.home() / "Library" / "Logs" / "hibernate-warning.err"
DEFAULT_PERCENT = 2
POLL_SECONDS = 10
SOUND_SECONDS = 60
SOUND_NAME = "Sosumi"
# Only the first 0.3s of the sound is audible, so four quick hits fill about 2 seconds.
SOUND_HITS = (0, 0.55, 1.1, 1.65)
TEST_SECONDS = 10
WIDTH, HEIGHT = 640, 260


@dataclass(frozen=True)
class Battery:
    percent: int
    plugged_in: bool


def parse_battery(report: str) -> Battery | None:
    match = re.search(r"(\d+)%", report)
    if match is None:
        return None
    return Battery(percent=int(match.group(1)), plugged_in="'Battery Power'" not in report)


def read_battery() -> Battery | None:
    done = subprocess.run(["/usr/bin/pmset", "-g", "batt"], capture_output=True, text=True)
    return parse_battery(done.stdout)


def warning_text(battery: Battery | None, threshold: int) -> str | None:
    if battery is None or battery.plugged_in or battery.percent > threshold:
        return None
    when = "any moment now" if battery.percent <= 1 else "in about 2-3 minutes"
    return f"Battery at {battery.percent}%.\nYour Mac will hibernate {when}.\nSave your work."


def add_label(
    panel: AppKit.NSPanel, text: str, *, size: float, y: float, height: float, color: AppKit.NSColor
) -> None:
    label = AppKit.NSTextField.wrappingLabelWithString_(text)
    label.setFrame_(AppKit.NSMakeRect(30, y, WIDTH - 60, height))
    label.setAlignment_(AppKit.NSTextAlignmentCenter)
    label.setFont_(AppKit.NSFont.boldSystemFontOfSize_(size))
    label.setTextColor_(color)
    label.setSelectable_(False)
    panel.contentView().addSubview_(label)


def show_panel(screen: AppKit.NSScreen, text: str) -> AppKit.NSPanel:
    frame = screen.frame()
    x = frame.origin.x + (frame.size.width - WIDTH) / 2
    y = frame.origin.y + (frame.size.height - HEIGHT) / 2
    # Non-activating: the box must not steal the keyboard while you are saving work.
    panel = AppKit.NSPanel.alloc().initWithContentRect_styleMask_backing_defer_(
        AppKit.NSMakeRect(x, y, WIDTH, HEIGHT),
        AppKit.NSWindowStyleMaskBorderless | AppKit.NSWindowStyleMaskNonactivatingPanel,
        AppKit.NSBackingStoreBuffered,
        False,
    )
    panel.setReleasedWhenClosed_(False)
    panel.setHidesOnDeactivate_(False)
    panel.setMovableByWindowBackground_(True)
    panel.setLevel_(AppKit.NSScreenSaverWindowLevel)
    panel.setCollectionBehavior_(
        AppKit.NSWindowCollectionBehaviorCanJoinAllSpaces
        | AppKit.NSWindowCollectionBehaviorFullScreenAuxiliary
        | AppKit.NSWindowCollectionBehaviorStationary
    )
    panel.setOpaque_(False)
    panel.setBackgroundColor_(AppKit.NSColor.clearColor())
    box = AppKit.NSBox.alloc().initWithFrame_(AppKit.NSMakeRect(0, 0, WIDTH, HEIGHT))
    box.setBoxType_(AppKit.NSBoxCustom)
    box.setBorderWidth_(0)
    box.setCornerRadius_(24)
    box.setFillColor_(AppKit.NSColor.colorWithSRGBRed_green_blue_alpha_(0.11, 0.11, 0.12, 1))
    panel.contentView().addSubview_(box)
    add_label(panel, "Plug in now!", size=48, y=150, height=70, color=AppKit.NSColor.systemOrangeColor())
    add_label(panel, text, size=22, y=45, height=80, color=AppKit.NSColor.whiteColor())
    panel.orderFrontRegardless()
    return panel


def play_sound() -> None:
    sound = AppKit.NSSound.soundNamed_(SOUND_NAME)
    if sound is None:
        AppKit.NSBeep()
        return

    def hit() -> None:
        sound.stop()
        sound.play()

    for delay in SOUND_HITS:
        AppHelper.callLater(delay, hit)


def make_tick(get_text: Callable[[], str | None], play: Callable[[], None]) -> Callable[[object], None]:
    shown_text: str | None = None
    shown_frames: list[AppKit.NSRect] = []
    panels: list[AppKit.NSPanel] = []
    ticks_shown = 0

    def tick(_timer: object) -> None:
        nonlocal shown_text, shown_frames, panels, ticks_shown
        text = get_text()
        if text and ticks_shown % (SOUND_SECONDS // POLL_SECONDS) == 0:
            play()
        ticks_shown = ticks_shown + 1 if text else 0
        screens = AppKit.NSScreen.screens()
        frames = [screen.frame() for screen in screens]
        if text == shown_text and (text is None or frames == shown_frames):
            return
        for panel in panels:
            panel.close()
        panels = [show_panel(screen, text) for screen in screens] if text else []
        shown_text, shown_frames = text, frames

    return tick


def run_app(get_text: Callable[[], str | None], *, stop_after: float | None = None) -> None:
    app = AppKit.NSApplication.sharedApplication()
    app.setActivationPolicy_(AppKit.NSApplicationActivationPolicyAccessory)
    tick = make_tick(get_text, play_sound)
    tick(None)
    AppKit.NSTimer.scheduledTimerWithTimeInterval_repeats_block_(POLL_SECONDS, True, tick)
    if stop_after is not None:
        AppHelper.callLater(stop_after, AppHelper.stopEventLoop)
    AppHelper.runEventLoop(installInterrupt=True)


def cmd_watch(args: argparse.Namespace) -> None:
    run_app(lambda: warning_text(read_battery(), args.percent))


def cmd_test(args: argparse.Namespace) -> None:
    fake = Battery(percent=args.percent, plugged_in=False)
    run_app(lambda: warning_text(fake, args.percent), stop_after=TEST_SECONDS)


def cmd_install(args: argparse.Namespace) -> None:
    uv = shutil.which("uv")
    if uv is None:
        raise SystemExit("error: uv not found on PATH")
    script = str(Path(__file__).resolve())
    plist = {
        "Label": LABEL,
        "ProgramArguments": [uv, "run", "--script", script, "watch", "--percent", str(args.percent)],
        "RunAtLoad": True,
        "KeepAlive": True,
        "ProcessType": "Interactive",
        "StandardErrorPath": str(LOG_PATH),
    }
    PLIST_PATH.parent.mkdir(parents=True, exist_ok=True)
    PLIST_PATH.write_bytes(plistlib.dumps(plist))
    domain = f"gui/{os.getuid()}"
    subprocess.run(["launchctl", "bootout", f"{domain}/{LABEL}"], capture_output=True)
    subprocess.run(["launchctl", "bootstrap", domain, str(PLIST_PATH)], check=True)
    print(f"installed and started; warns at {args.percent}%")


def cmd_uninstall(_args: argparse.Namespace) -> None:
    subprocess.run(["launchctl", "bootout", f"gui/{os.getuid()}/{LABEL}"], capture_output=True)
    PLIST_PATH.unlink(missing_ok=True)
    print("uninstalled")


def percent(value: str) -> int:
    number = int(value)
    if not 1 <= number <= 100:
        raise argparse.ArgumentTypeError("must be between 1 and 100")
    return number


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    subs = parser.add_subparsers(dest="command", required=True)
    for name, handler, summary in (
        ("watch", cmd_watch, "watch the battery in this terminal"),
        ("test", cmd_test, f"show the box for {TEST_SECONDS} seconds"),
        ("install", cmd_install, "run in the background from every login"),
    ):
        sub = subs.add_parser(name, help=summary)
        sub.add_argument("--percent", type=percent, default=DEFAULT_PERCENT, help="warn at this charge")
        sub.set_defaults(run=handler)
    subs.add_parser("uninstall", help="stop and remove it").set_defaults(run=cmd_uninstall)
    args = parser.parse_args()
    args.run(args)


if __name__ == "__main__":
    main()
