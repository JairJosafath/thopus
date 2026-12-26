// What a box and a link may be. A link is written cause first: change the
// first end and the second may break. So "outgoing" is what breaks and
// "incoming" is what it rests on.
package Onto {
	private import ScalarValues::*;

	enum def Standing { enum stated; enum assumed; enum checked; }
	enum def Scope { enum check; enum ask; enum step; }
	enum def Sign { enum helps; enum hurts; }

	part def Goal :> Planes::Why { attribute scope : Scope; attribute standing : Standing; attribute measure : String[0..1]; }
	part def Actor :> Planes::Who { attribute scope : Scope; attribute standing : Standing; attribute outside : Boolean[0..1]; }
	action def Work { attribute scope : Scope; attribute standing : Standing; attribute trigger : String[0..1]; attribute byNature : Boolean[0..1]; }
	item def Thing :> Planes::Exists { attribute scope : Scope; attribute standing : Standing; attribute origin : String[0..1]; attribute personal : Boolean[0..1]; attribute keep : String[0..1]; attribute holds : String[0..*] ordered; attribute states : String[0..*] ordered; }
	part def Component :> Planes::Build { attribute scope : Scope; attribute standing : Standing; }
	part def Rule :> Planes::Pin { attribute text : String; attribute source : String[0..1]; attribute passes : String[0..1]; attribute fails : String[0..1]; }
	part def Question :> Planes::Pin { attribute text : String; attribute assumed : String[0..1]; attribute answer : String[0..1]; }

	abstract connection def Link { attribute standing : Standing[0..1]; attribute onlyIf : String[0..1]; end source; end target; }
	connection def Wants :> Link { end part :>> source : Actor; end part :>> target : Goal; }
	connection def Does :> Link { end part :>> source : Actor; end action :>> target : Work; }
	connection def Performs :> Link { end part :>> source : Component; end action :>> target : Work; }
	connection def Serves :> Link { attribute sign : Sign; end action :>> source : Work; end part :>> target : Goal; }
	connection def Changes :> Link { attribute effect : String; attribute brings : String[0..1]; end action :>> source : Work; end item :>> target : Thing; }
	connection def Tells :> Link { end action :>> source : Work; end part :>> target : Actor; }
	connection def Influences :> Link { end part :>> source : Goal; end part :>> target : Goal; }
	connection def LeadsTo :> Link { end action :>> source : Work; end action :>> target : Work; }
	connection def ReadBy :> Link { end item :>> source : Thing; end action :>> target : Work; }
	connection def OwnedBy :> Link { end item :>> source : Thing; end part :>> target : Component; }
	connection def RelatedFrom :> Link { attribute verb : String; attribute many : String[0..1]; end item :>> source : Thing; end item :>> target : Thing; }
	connection def UsedBy :> Link { attribute carries : String[0..1]; end part :>> source : Component; end part :>> target : Component; }
	connection def About :> Link { end part :>> source : Planes::Pin; end :>> target; }
}
