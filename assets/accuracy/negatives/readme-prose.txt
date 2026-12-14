# Widget Counter

Widget Counter counts widgets in a directory tree and prints a summary.

## Features

- Counts by extension
- Follows symbolic links only when asked
- Writes a CSV report

## Getting started

Download a release for your platform from the project page and put the
binary somewhere on your PATH. The tool has no configuration file; every
option is a command line flag.

## Command line

Run `widget-counter --help` to see the flags. The most used one is
`--csv`, which writes the counts to a file instead of the terminal.
