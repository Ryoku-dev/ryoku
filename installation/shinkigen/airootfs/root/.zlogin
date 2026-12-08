# shellcheck shell=bash
# Shinkigen: start the GUI installer automatically, but only on the first virtual
# console. shinkigen-session hands tty1 to the text installer itself when the GUI
# cannot run. Other VTs and the serial console (ttyS0) stay a plain root shell so
# you can recover or run the backend by hand.
if [[ "$(tty)" == /dev/tty1 ]]; then
  if [[ -x /usr/local/bin/shinkigen-session ]]; then
    /usr/local/bin/shinkigen-session
  else
    /usr/local/bin/ryoku-installer-session
  fi
fi
