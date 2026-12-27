# Prompts

Model / agent: Claude Opus 5.6 via Claude Code.

## Initial prompt

> Currently what happens is that when my mac has low battery it suddenly goes into hibernate mode.
> I need it to basically popup a notification in middle of the screen mentioning that It will
> hibernate now basically about 2-3 mins before it hibernates should be something that I cannot close

## Iterations

1. The agent read `pmset -g log`: the last low-power sleep happened at 1%, after draining 7% to 1%
   in 24 minutes. It proposed a background helper that warns at 2%, or at 3% for more margin.
   The user approved 2%.
2. After seeing the first version, which was solid red:

   > background color is quite bad

   The box became dark grey with an orange title.
3. The box became draggable:

   > can we allow to move it
4. A sound plays when the box appears and every minute after:

   > Also add sound notification every 1 minute
5. The sound changed from Sosumi to the built-in macOS alarm, cut to 5 seconds:

   > Use alarm /warning notification sound.
6. The sound went back to Sosumi, played once each minute:

   > don't run continue for long older one was ok in terms of sound and only once
7. The same sound plays four times in quick succession to fill 2 seconds. Slowing it down did not
   work, because only its first 0.3 seconds is audible:

   > slightly longer maybe for 2seconds
8. The Python script and launchd agent were replaced by a Swift menu bar app, with a GitHub release
   that builds a DMG. The user chose the free route, so the app is ad-hoc signed and not notarized:

   > How to package and release this as an app that can be used by anyone using a mac

   > Free. No make it as part of vibe-coding replace this including a github release generating dmg
