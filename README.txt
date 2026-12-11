PARROT PALS - Sunny (yellow) and Pepper (grey)

START
  Unzip the folder anywhere and double-click ParrotPals.exe. Nothing to install.
  The app is not code-signed, so Windows SmartScreen may say "Windows protected
  your PC". Click "More info", then "Run anyway".

PLAY
  Click a bird ............ hearts, hops, chirps (poke too often and it flies off)
  Click a sleeping bird ... wakes it up
  Rub the mouse over it ... petting
  Drag and drop ........... pick it up, throw it; it flutters down
  Right-click a bird or the tray icon:
     Come here, Give a treat, Throw a ball, Chase my mouse, Nap time, Wake up,
     size, sounds (off by default), stay on taskbar, click-through,
     start with Windows, quit
  Ctrl+Alt+P .............. hide / show instantly

WHAT THEY DO ON THEIR OWN
  Walk, run, hop, fly, perch on your windows, stretch, preen, peck, play with a
  ball, play tag, visit each other, chase your pointer, and nap on the taskbar
  (more when you are away or late at night). They greet you when you come back.

STAYING OUT OF YOUR WAY
  They never take keyboard focus, have no window or taskbar button, calm down
  while you type, and hide during fullscreen games, videos and slideshows.
  Empty space around them passes clicks through. If a bird covers something you
  need, drag it away or turn on "Click-through".

PRIVACY
  No internet access. No keyboard or mouse hooks. It reads the pointer position,
  time since your last input, and window positions (to perch on them).

REMOVE
  Untick "Start with Windows", quit, delete the folder, and delete
  %APPDATA%\ParrotPals (settings and crash log).

BUILD FROM SOURCE (optional, needs Go 1.24+)
  cd source
  go build -ldflags "-s -w -H windowsgui" -o ParrotPals.exe .
