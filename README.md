# Black box reader

A small Windows program that shows which iRacing black box is open. iRacing doesn't share that with other programs, so
this reads it off the screen.

![The window, showing Fuel](docs/window.png)

It knows all 11: Lap Timing, Standings, Relative, Fuel, Tires, Tire Info, Pit-Stop Adjustments, In-Car Adjustments,
Quick Settings, Radio and Weather. With no box open it says None.

It's new, and it has only been tried in the game on one PC so far. If it gets something wrong on yours, please open an
issue and attach the log.

## Use it

1. Download the zip from [Releases](https://github.com/sluciow/black-box-reader/releases) and unzip it. There's nothing
   to install.
2. Set iRacing to run in a borderless window. In full screen its picture may come out black.
3. Get in the car and run `BlackBoxReader.exe`. Windows may warn you, because the program isn't signed.
4. Keep its window off the black box, and open any box. It finds the title within a couple of seconds, and remembers
   where it is for next time.

The buttons:

- **Find it again:** it searches by itself if you move the box, but this makes it start over right away.
- **Test frame rate:** takes a minute, on track, and compares your frame rate with reading on and off. Uncap your frame
  rate first, or both show the cap.
- **Keys** and **Make Stream Deck buttons:** see below.
- **Save log to send:** makes `black-box-log.zip`, to attach to an issue.

## A button that opens a box and never closes it

In iRacing, a black box's key also closes that box if it's already open. This program can press the key only when it's
needed: if Fuel is open it does nothing, and otherwise it presses Fuel's key once.

1. Open any black box in iRacing and let the program find it once.
2. Press **Make Stream Deck buttons**. It makes a folder with one file for each box, such as `Open Fuel.exe`.
3. On the Stream Deck, add an **Open** action and choose the file. Anything else that can open a file works too.

- **iRacing has to be the window you're in**, with the black box in view.
- **When it can't tell which box is open, it presses nothing.** The reason goes in the log.
- **It starts with iRacing's usual keys**, F1 to F11. If yours are different, press **Keys**, click a box and press its
  key, with Ctrl, Shift or Alt if you like. The buttons you've already made use the new key right away.
- **SimHub's Control Mapper:** if a box is on a role in iRacing, press **SimHub** next to it on the Keys page and pick the
  role. SimHub has to be running, then and when you use the button. This hasn't been tried with the real SimHub yet.
- **After updating the program**, press the button again to update the files.

From a script, `BlackBoxReader.exe -open Fuel` does the same (add `-key F4` for another key), and `BlackBoxReader.exe -read` prints the open box.
Neither needs the window to be running.

## How it works

1. **It finds iRacing's window** and takes a picture of it, like a screenshot.
2. **It looks for a title.** Every black box has its name at the top left, in the same yellow. The program keeps only
   what's that yellow, picks out anything shaped like a line of letters, and compares it with the 11 titles in `titles/`.
   It tries different sizes, so your resolution and interface size shouldn't matter. A title also has to be on the box's
   dark background, which rules out yellow curbs and cars.
3. **It remembers the spot.** From then on it copies only a small strip of the screen there, 10 times a second, and takes
   the title that matches best.
4. **It follows a title that moves.** Boxes with more in them, like Weather, are taller, so their title sits higher. When
   the title isn't where it was, the program looks up and down from there, and then over the rest of the window.
5. **It waits for two looks in a row to agree** before it changes its answer, so a change shows in about a quarter of a
   second.

`read.go` has all of that, and nothing in it needs Windows, so it's the part to borrow for your own project.

## Questions

- **Triple screens?** It looks over iRacing's whole window, however wide, so the box can be on any of them.
- **VR?** No. The black box has to be on a normal screen.
- **Does it cost frame rate?** On the first PC it was tried on, it held the 90 frames a second it was capped at. **Test frame
  rate** tells you for yours. A button that opens a box only looks when you press it.
- **Does it touch the game?** It looks at the screen, and reads the frame rate iRacing shares with other programs. The
  only key it presses is the box's own, when you use a button that opens one. If you pick a SimHub role, it asks
  SimHub on your PC to press it. It doesn't connect to the internet.
- **It says another window is in front?** It can only see what you can see, so iRacing has to be showing where the box is.
- **What does it save?** A log in `BlackBoxReader` in your user folder, with small pictures of the title strip. Look
  through them before you send them to anyone.
- **What if iRacing changes how the titles look?** The pictures in `titles/` need making again. Each is a grayscale cut of
  the title, white where it's yellowest.

## Build it

With [Go](https://go.dev/dl/) 1.27 or newer:

    GOOS=windows CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o BlackBoxReader.exe .

In PowerShell, on Windows:

    go build -trimpath -ldflags "-s -w -H windowsgui" -o BlackBoxReader.exe .

`go test ./...` runs the tests, on any system. To test on your own pictures, set `BLACKBOX_SHOTS` to a folder with a PNG
of each box, named after it (`Fuel.png`), and one with no box open (`none.png`).

## License

The code is under the [MIT license](LICENSE). The fonts are Figtree and Rubik, under the
[SIL Open Font License](ui/fonts/OFL.txt). This isn't made or endorsed by iRacing. iRacing is a trademark of iRacing.com
Motorsport Simulations, LLC, and the title lettering in `titles/` comes from its game.
