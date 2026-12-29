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

- **Find it again:** press this if you move the black box sideways or change the interface size.
- **Test frame rate:** takes a minute, on track, and compares your frame rate with reading on and off. Uncap your frame
  rate first, or both show the cap.
- **Save log to send:** makes `black-box-log.zip`, to attach to an issue.

## How it works

1. **It finds iRacing's window** and takes a picture of it, like a screenshot.
2. **It looks for a title.** Every black box has its name at the top left, in the same yellow. The program keeps only
   what's that yellow, picks out anything shaped like a line of letters, and compares it with the 11 titles in `titles/`.
   It tries different sizes, so your resolution and interface size shouldn't matter. A title also has to be on the box's
   dark background, which rules out yellow curbs and cars.
3. **It remembers the spot.** From then on it copies only a small strip of the screen there, 10 times a second, and takes
   the title that matches best.
4. **It follows a title that moves.** Boxes with more in them, like Weather, are taller, so their title sits higher. When
   the title isn't where it was, the program looks up and down from there.
5. **It waits for two looks in a row to agree** before it changes its answer, so a change shows in about a quarter of a
   second.

`read.go` has all of that, and nothing in it needs Windows, so it's the part to borrow for your own project.

## Questions

- **Triple screens?** It looks over iRacing's whole window, however wide, so the box can be on any of them.
- **VR?** No. The black box has to be on a normal screen.
- **Does it cost frame rate?** The strip is tiny, but it hasn't been measured properly. **Test frame rate** tells you for
  your PC.
- **Does it touch the game?** No. It looks at the screen, and reads the frame rate iRacing shares with other programs. It
  doesn't press keys, change iRacing or connect to the internet.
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
