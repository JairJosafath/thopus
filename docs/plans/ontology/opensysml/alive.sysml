// What the prototype can't do: run a rule's examples, and walk the states.
package Alive {
	private import ScalarValues::*;

	// R1: 30 days from receiving the deposit to protect it.
	constraint def InTime { in paid : Integer; in protectedOn : Integer; protectedOn - paid <= 30 }
	constraint passes : InTime { in :>> paid = 0; in :>> protectedOn = 19; }  // paid 1 March, protected 20 March
	constraint fails : InTime { in :>> paid = 0; in :>> protectedOn = 45; }   // paid 1 March, protected 15 April

	attribute def Send; attribute def Dispute; attribute def File; attribute def Paid; attribute def Drop;
	state def CaseLife {
		entry; then open;
		state open; state asked; state disputed; state 'in court'; state closed;
		transition first open accept Send then asked;
		transition first asked accept Dispute then disputed;
		transition first asked accept File then 'in court';
		transition first disputed accept File then 'in court';
		transition first asked accept Paid then closed;
		transition first disputed accept Paid then closed;
		transition first 'in court' accept Paid then closed;
		transition first open accept Drop then closed;
	}
}
