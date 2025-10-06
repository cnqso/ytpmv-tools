# ytpmv-tools

## Still working on it! This readme is more aspirational than true. Right now I have tone generation and midi parsing going good. Track generation up next, compilation after that, user-friendliness after that

A number of tools for pitching, sequencing, and interpolating videos, built on Go and FFmpeg.

* From an input clip and octave range, generates all 12-tone pitches
* From a MIDI track, generates a full sequence with the given "instrument"
* Can combine all midi tracks into a complete video

The project is capable of generating full ytpmv-style videos when provided with a MIDI input. It may also be used by advanced users to generate indiviudal notes, tracks, or sequences in a broader project.

ytpmv-tools is different than other similar libraries because it is
* Not tied to a single (or any) video editing software
* Provides access to all levels of generation
* Easy for less-technical people to configure
* Faster

TODO:
  * MIDI sequencing - individual tracks
  * MIDI sequence concatenation
  * Drum support
  * Robust configuration language
  * Make pingpong looping more seamless

POTE:
  * Automatic pitch detection
  * Multisyllabic generation
