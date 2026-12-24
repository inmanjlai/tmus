TMUS 1.0.0 is a Linux terminal player for Jellyfin, rewritten in Go with Bubble Tea. It includes synchronized lyrics, album artwork, a playback queue and saved preferences.

**For local music folders and VLC, stay on [0.5.1](https://pypi.org/project/tmus/0.5.1/)** using `pipx install --force 'tmus==0.5.1'`. If you'd like local playback back, [tell me how you use it](https://github.com/inmanjlai/tmus/issues/new?title=Local%20playback). I may bring it back if there's interest.

For 1.0.0, install Go 1.26+, GCC, pkg-config and libmpv development files on Linux, then run `pipx install tmus==1.0.0`. Installation builds the native executable from source.
