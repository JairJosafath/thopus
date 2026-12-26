// The questions, as OpenSysML document queries. Each gap column is true when something is missing.
package Ask {
	private import DocumentQueries::*;
	private import ScalarValues::*;
	private import KerML::Root::Element;

	calc def Of :> Query { in kind : String; WhereType(source = OwnedElements(source = Named("Deposit")), type = kind) }

	calc def Get :> Query { in x : Element; Project(source = x, properties = ("shortName", "name", "scope", "standing")) }
	calc def LinksOf :> Query { in x : Element;
		WhereText(source = Project(source = Of(kind = "Onto::Link"), properties = ("source", "target", "onlyIf", "effect", "standing"), tolerate = true,
			columns = (Column(name = "touches", cell = { in row : KerML::Kernel::Connector;
				row.connectorEnd->ControlFunctions::collect {in e : KerML::Core::Feature; e.chainingFeature->SequenceFunctions::last()}->SequenceFunctions::includes(x) }))),
			columns = "touches", operator = "=", value = "true") }
	calc def Breaks :> Query { in x : Element; in steps : Integer default 9; RelatedElements(source = x, relationshipKind = "connection", direction = "outgoing", maxDepth = steps) }
	calc def Rests :> Query { in x : Element; in steps : Integer default 9; RelatedElements(source = x, relationshipKind = "connection", direction = "incoming", maxDepth = steps) }

	calc def GoalGaps :> Query {
		Project(source = Of(kind = "Onto::Goal"), properties = ("name"), columns = (
			Column(name = "Nothing we do serves this goal", cell = { in row : Onto::Goal; not (Of(kind = "Onto::Serves")->ControlFunctions::exists {in l : Onto::Serves; l.target == row and l.sign != Onto::Sign::hurts}) }),
			Column(name = "Nobody wants this goal", cell = { in row : Onto::Goal; not (Of(kind = "Onto::Wants")->ControlFunctions::exists {in l : Onto::Wants; l.target == row}) }),
			Column(name = "No way to tell when this goal is reached", cell = { in row : Onto::Goal; row.measure->SequenceFunctions::isEmpty() }))) }
	calc def ActorGaps :> Query {
		Project(source = Of(kind = "Onto::Actor"), properties = ("name"), columns = (
			Column(name = "Connected to nothing", cell = { in row : Onto::Actor; not (Of(kind = "Onto::Link")->ControlFunctions::exists {in l : Onto::Link; l.source == row or l.target == row}) }))) }
	calc def WorkGaps :> Query {
		Project(source = Of(kind = "Onto::Work"), properties = ("name"), columns = (
			Column(name = "Nobody does this, and no part performs it", cell = { in row : Onto::Work; (row.byNature ?? false) == false
				and not (Of(kind = "Onto::Does")->ControlFunctions::exists {in l : Onto::Does; l.target == row})
				and not (Of(kind = "Onto::Performs")->ControlFunctions::exists {in l : Onto::Performs; l.target == row}) }),
			Column(name = "Nothing starts this", cell = { in row : Onto::Work; row.trigger->SequenceFunctions::isEmpty()
				and not (Of(kind = "Onto::LeadsTo")->ControlFunctions::exists {in l : Onto::LeadsTo; l.target == row}) }),
			Column(name = "Changes nothing and tells nobody", cell = { in row : Onto::Work;
				not (Of(kind = "Onto::Changes")->ControlFunctions::exists {in l : Onto::Changes; l.source == row})
				and not (Of(kind = "Onto::Tells")->ControlFunctions::exists {in l : Onto::Tells; l.source == row}) }))) }
	calc def ThingGaps :> Query {
		Project(source = Of(kind = "Onto::Thing"), properties = ("name"), columns = (
			Column(name = "Nothing ever makes or changes this", cell = { in row : Onto::Thing; (row.origin ?? "") != "given" and not (Of(kind = "Onto::Changes")->ControlFunctions::exists {in l : Onto::Changes; l.target == row}) }),
			Column(name = "No part keeps this", cell = { in row : Onto::Thing; (row.origin ?? "") != "given" and not (Of(kind = "Onto::OwnedBy")->ControlFunctions::exists {in l : Onto::OwnedBy; l.source == row}) }),
			Column(name = "Never reached", cell = { in row : Onto::Thing; row.states->SequenceFunctions::excluding(row.states->SequenceFunctions::head())->ControlFunctions::reject {in s : String;
				Of(kind = "Onto::Changes")->ControlFunctions::exists {in l : Onto::Changes; l.target == row and l.brings == s}} }))) }
	calc def ComponentGaps :> Query {
		Project(source = Of(kind = "Onto::Component"), properties = ("name"), columns = (
			Column(name = "This part performs nothing", cell = { in row : Onto::Component; not (Of(kind = "Onto::Performs")->ControlFunctions::exists {in l : Onto::Performs; l.source == row}) }))) }
	calc def RuleGaps :> Query {
		Project(source = Of(kind = "Onto::Rule"), properties = ("name"), columns = (
			Column(name = "Rule without an example that passes and one that fails", cell = { in row : Onto::Rule; row.passes->SequenceFunctions::isEmpty() or row.fails->SequenceFunctions::isEmpty() }))) }
	calc def OpenQuestions :> Query { Project(source = Of(kind = "Onto::Question"), properties = ("text", "assumed", "answer")) }
}
