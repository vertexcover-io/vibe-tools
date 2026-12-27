# hibernate-warning

Pops up a big dark box in the middle of every screen shortly before a Mac on low battery
hibernates. The box has no close button, but you can drag it out of the way. It goes away when you
plug in.

```bash
uv run --script hibernate-warning.py test       # show the box for 10 seconds
uv run --script hibernate-warning.py install    # run in the background from every login
uv run --script hibernate-warning.py uninstall  # stop and remove it
```

It checks the battery every 10 seconds and warns at 2%. To warn earlier, install with a higher
number: `install --percent 3`.

The "2-3 minutes" is an estimate. macOS does not announce when it will hibernate. On the Mac this
was built for, it slept at 1% and lost about 1% every 4 minutes. A heavy load drains faster.

A 2-second burst of four quick sounds plays when the box appears, then again every minute until you plug in. It follows your Mac's volume, so a muted Mac stays silent.

The box does not take the keyboard, so you can still save your work. Install again if you move
this folder. Errors go to `~/Library/Logs/hibernate-warning.err`.
