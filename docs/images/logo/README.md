# The logo of thopus

![Sixteen tiles. The horizontal logo, the stacked one, the name and the mark, each in colour on light, in colour on dark, in black and in white.](examples/overview.svg)

| Folder | What | Use it |
| --- | --- | --- |
| [`horizontal/`](horizontal) | the mark with the name beside it | first of all, wherever it fits |
| [`stacked/`](stacked) | the mark above the name | in a square or narrow place |
| [`name/`](name) | the name alone | where the mark is already near |
| [`mark/`](mark) | the mark alone; `-32` and `-16` are drawn for that many pixels | where the name is already near, or there is no room |
| [`avatar/`](avatar) | the mark on its own background | as a profile picture, also a round one |
| [`examples/`](examples) | the pictures of the guidelines | not to download |

| A name ends in | Use it |
| --- | --- |
| `-on-light` | on white or a light background |
| `-on-dark` | on black or a dark background |
| `-black`, `-white` | where there is one colour, or on a photo or a strong colour |

SVG stays sharp at any size. The PNGs have no background, except the avatars.

**[The guidelines](../../help/logo.md)** say how much room it needs, how small it may be, how to write the
name, and what you may do with it.

## Change it

Every file here but this one is made from [`logo.yaml`](logo.yaml), and so are the logo in the banners and on
the social preview, the favicons, and the mark on the docs site and in the UI. Change it there, then:

```sh
cd docs/site
go run . logo
```

A test in `docs/site` fails when a file no longer matches. The colours stand in the guidelines too, and the
same test compares them. After a change, upload `docs/images/social-preview.png` again in the repository's
settings on GitHub, which keeps a copy.
