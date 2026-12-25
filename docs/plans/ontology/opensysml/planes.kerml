// The five layers and the pins. Disjoint, so a link that joins the wrong ones is reported.
package Planes {
	struct Why disjoint from Who, Exists, Build, Pin;
	struct Who disjoint from Exists, Build, Pin;
	struct Exists disjoint from Build, Pin;
	struct Build disjoint from Pin;
	struct Pin;
}
