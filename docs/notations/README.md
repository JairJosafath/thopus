# Notations

thopus draws an ontology in the notation of each field, so that someone from
that field recognises it at a glance. One page per notation has its rules, its
styling, its source, and a right and a wrong example.

| Notation | Shows | Easy view |
| --- | --- | --- |
| [C4](c4.md) | the software | [who works with it](pictures/c4-context-easy.svg), [what it is made of](pictures/c4-easy.svg) |
| [Crow's foot](erd.md) | the data | [what is kept](pictures/erd-easy.svg) |
| [BPMN](bpmn.md) | the process | [how it goes](pictures/bpmn-easy.svg) |
| [UML state machine](states.md) | the states | [what happens to it](pictures/states-easy.svg) |
| [DMN](decisions.md) | the decisions | [the rules in sentences](pictures/decisions-easy.svg) |
| [Privacy register](register.md) | personal data and the law | [the same in sentences](pictures/register-easy.svg) |
| [Kubernetes](kubernetes.md) | what runs in a cluster | [how it runs](pictures/kubernetes-easy.svg) |
| [AWS](aws.md) | what runs in Amazon | [what is used](pictures/aws-easy.svg) |

The [easy view](easy.md) is for people who don't know the notation. It is made
from the same model as the strict drawing.

## From an ontology

An agent asks for any of them as text:

```sh
thopus-agent context draw                    # which there are, and which can't be drawn yet
thopus-agent context draw states/case        # one as text
thopus-agent context draw -svg states/case   # the picture; -easy gives the easy view
```

What a diagram needs and the ontology doesn't say is a gap. The strict drawing
then isn't made, its text says what is missing, and the easy view is still there.
[From the ontology](from-the-ontology.md) says what each diagram reads.

## Rules of every drawing

| Rule | Asks |
| --- | --- |
| `title`, `version` | It says what it shows, and which version of the ontology it is drawn from. |
| `symbols`, `styling` | Only the symbols, line ends, dashes, weights and colours of its notation. |
| `legend` | Where the notation asks for one, it explains every symbol in the drawing. |
| `names`, `labels` | No two things have one id, and no text is empty. |
| `overlap`, `cut-off` | Nothing is on something else, or runs off the page or out of its box. |
| `line-through-box`, `line-through-text`, `line-on-line` | A line keeps to itself, and only crosses another. |
| `straight`, `loose-end` | Lines have right angles, and both ends touch the outline of what they connect. |
| `readable` | Text has a contrast of 4.5 and lines of 3, in light and dark ([WCAG 2.2](https://www.w3.org/TR/WCAG22/), 1.4.3 and 1.4.11), and letters are at least 10 pixels high. |

Contrast is a difference in brightness, so what passes is read without colour
too. In print a drawing is always light.

## The file

A drawing is one SVG file, which needs no font, script or network. The same
ontology gives the same bytes on every machine. The file is sealed: a drawing that
was changed by hand doesn't pass `drawing.Verify`. Every drawing also has a text
form, for agents: [the containers as text](pictures/c4.txt).

A product has its official logo beside its name when its licence allows it;
[the list](../../internal/drawing/logos/files/README.md) says which.

The pictures here are golden files: the tests draw them again and compare the
bytes. To change them on purpose, run
`go test ./internal/drawing/example -update` and look at each.
