# Black box reader

A small Windows program that shows which iRacing black box is open. iRacing doesn't share that with other programs, so
this reads it off the screen.

**It's an early test.** Its first try in the game read most boxes, and showed that some change height. This version
follows a title that moves, but that hasn't been checked in the game yet.

![The window, showing Fuel](docs/window.png)

It knows Lap Timing, Standings, Relative, Fuel, Tires, Tire Info, Pit-Stop Adjustments, In-Car Adjustments,
Quick Settings, Radio and Weather.

## Use it

1. Set iRacing to run in a borderless window. Full screen may come out black, and VR won't work.
2. Get in the car and run `BlackBoxReader.exe`. Windows may warn you, because the program isn't signed.
3. Keep its window off the black box, and open any box. It finds the title by itself and remembers where it is.

- **Find it again:** press this if you move the black box sideways or change the interface size.
- **Test frame rate:** takes a minute, on track, and compares your frame rate with reading on and off. Uncap your frame
  rate first, or both show the cap.
- **Save log to send:** makes `black-box-log.zip`, to attach to a bug report.

## What it does on your PC

- It copies one small strip of the screen 10 times a second, or a taller one when the title isn't there, and reads the frame rate iRacing shares with other
  programs. To find the title the first time, it looks at iRacing's whole window.
- It doesn't press keys, change iRacing or connect to the internet.
- It keeps a log in `BlackBoxReader` in your user folder, with small pictures of the title strip. Look through them
  before you send them to anyone.

## How it reads

Every title is the same yellow, in the same place. The program keeps only what's that yellow, compares it with the 11
titles in `titles/`, and takes the closest. Two looks in a row have to agree, so a change shows in about a quarter of a
second. Boxes with more in them are taller, which moves the title, so if it isn't where it was, the program looks up and
down from there. `read.go` is the part to borrow for your own project.

If iRacing changes how the titles look, the pictures in `titles/` need making again. Each is a grayscale cut of the
title, white where it's yellowest.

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
