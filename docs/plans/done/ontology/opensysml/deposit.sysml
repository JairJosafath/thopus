package Deposit {
	private import Onto::*;

	part <'g1'> 'Deposit back' : Goal { :>> scope = Scope::'ask'; :>> standing = Standing::stated; :>> measure = "share of cases where money is returned"; }
	part <'g2'> 'Tenant knows their rights' : Goal { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> measure = "tenant can say what they are owed and why"; }
	part <'g3'> 'No lawyer needed' : Goal { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> measure = "cases finished without paid help"; }
	part <'tenant'> 'Tenant' : Actor { :>> scope = Scope::'check'; :>> standing = Standing::stated; :>> outside = false; }
	part <'landlord'> 'Landlord' : Actor { :>> scope = Scope::'ask'; :>> standing = Standing::stated; :>> outside = true; }
	part <'scheme'> 'Deposit scheme' : Actor { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> outside = true; }
	part <'court'> 'County court' : Actor { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> outside = true; }
	action <'tell'> 'Describe the case' : Work { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> trigger = "landlord keeps the deposit"; }
	action <'assess'> 'Check what is owed' : Work { :>> scope = Scope::'check'; :>> standing = Standing::assumed; }
	action <'write'> 'Write the letter' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; }
	action <'send'> 'Send the letter' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; }
	action <'reply'> 'Landlord replies' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> byNature = true; }
	action <'dispute'> 'Open a scheme dispute' : Work { :>> scope = Scope::'step'; :>> standing = Standing::assumed; }
	action <'claim'> 'Prepare a court claim' : Work { :>> scope = Scope::'step'; :>> standing = Standing::assumed; }
	action <'paid'> 'Money comes back' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> byNature = true; }
	item <'case'> 'Case' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("lowest amount owed", "highest amount owed", "opened on", "decision", "closed on"); :>> states = ("open", "asked", "disputed", "in court", "closed"); }
	item <'tenancy'> 'Tenancy' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("address", "start", "end", "rent"); }
	item <'deposit'> 'Deposit' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("amount", "paid on", "lookup result (not checked, found, not found)", "protected on", "information given on", "scheme"); }
	item <'evidence'> 'Evidence' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("kind", "file", "taken on"); }
	item <'letter'> 'Letter' : Thing { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("text", "sent on", "reply by"); :>> states = ("draft", "sent", "answered"); }
	item <'rule'> 'Legal rule' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "given"; :>> personal = false; :>> holds = ("text", "source", "valid from", "scheme", "days", "checked on"); }
	part <'app'> 'Case app' : Component { :>> scope = Scope::'check'; :>> standing = Standing::assumed; }
	part <'rules'> 'Rules checker' : Component { :>> scope = Scope::'check'; :>> standing = Standing::assumed; }
	part <'writer'> 'Letter writer' : Component { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; }
	action <'look'> 'Look up protection' : Work { :>> scope = Scope::'check'; :>> standing = Standing::checked; :>> trigger = "case described"; }
	item <'deadline'> 'Deadline' : Thing { :>> scope = Scope::'step'; :>> standing = Standing::checked; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("what for", "last day", "rule"); }
	action <'warn'> 'Warn before a deadline' : Work { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> trigger = "a deadline comes near"; :>> byNature = true; }
	item <'pack'> 'Claim pack' : Thing { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("facts", "amount", "evidence list", "made on"); }
	action <'file'> 'File the claim' : Work { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> trigger = "the tenant has the claim pack"; }
	action <'drop'> 'Close without money' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> trigger = "the tenant stops or loses"; }
	action <'record'> 'Record the reply' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> trigger = "the landlord answers"; }
	action <'silence'> 'No reply in time' : Work { :>> scope = Scope::'ask'; :>> standing = Standing::assumed; :>> trigger = "the reply-by date passes"; :>> byNature = true; }
	action <'decide'> 'Decision comes in' : Work { :>> scope = Scope::'step'; :>> standing = Standing::assumed; :>> trigger = "the scheme or the court decides"; }
	item <'deduct'> 'Deduction' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("reason", "amount", "accepted by tenant"); }
	item <'contact'> 'Contact' : Thing { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> origin = "made"; :>> personal = true; :>> keep = "6 years after the case closes (assumed, see Q2)"; :>> holds = ("name", "email", "postal address", "role"); }
	part <'lawyer'> 'Housing lawyer' : Actor { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> outside = true; }
	action <'review'> 'Check legal texts' : Work { :>> scope = Scope::'check'; :>> standing = Standing::assumed; :>> trigger = "before launch and every six months"; }

	connection a1 : Wants connect 'tenant' to 'g1' { :>> standing = Standing::assumed; }
	connection a2 : Wants connect 'tenant' to 'g2' { :>> standing = Standing::assumed; }
	connection a3 : Serves connect 'assess' to 'g2' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection a4 : Serves connect 'send' to 'g1' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection b1 : Does connect 'tenant' to 'tell' { :>> standing = Standing::assumed; }
	connection b2 : Does connect 'tenant' to 'send' { :>> standing = Standing::assumed; }
	connection b3 : Performs connect 'app' to 'tell' { :>> standing = Standing::assumed; }
	connection b4 : Performs connect 'rules' to 'assess' { :>> standing = Standing::assumed; }
	connection b5 : Performs connect 'writer' to 'write' { :>> standing = Standing::assumed; }
	connection c2 : LeadsTo connect 'assess' to 'write' { :>> standing = Standing::assumed; :>> onlyIf = "something is owed"; }
	connection c3 : LeadsTo connect 'write' to 'send' { :>> standing = Standing::assumed; }
	connection c4 : LeadsTo connect 'send' to 'reply' { :>> standing = Standing::assumed; }
	connection d1 : Changes connect 'tell' to 'case' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection d2 : Changes connect 'tell' to 'tenancy' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection d3 : Changes connect 'tell' to 'deposit' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection d4 : ReadBy connect 'deposit' to 'assess' { :>> standing = Standing::assumed; }
	connection d5 : ReadBy connect 'rule' to 'assess' { :>> standing = Standing::assumed; }
	connection d6 : Changes connect 'write' to 'letter' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection d7 : Changes connect 'send' to 'letter' { :>> standing = Standing::assumed; :>> effect = "draft > sent"; :>> brings = "sent"; }
	connection d8 : ReadBy connect 'case' to 'write' { :>> standing = Standing::assumed; }
	connection d9 : Changes connect 'send' to 'case' { :>> standing = Standing::assumed; :>> effect = "open > asked"; :>> brings = "asked"; }
	connection e1 : OwnedBy connect 'case' to 'app' { :>> standing = Standing::assumed; }
	connection e2 : OwnedBy connect 'tenancy' to 'app' { :>> standing = Standing::assumed; }
	connection e3 : OwnedBy connect 'deposit' to 'app' { :>> standing = Standing::assumed; }
	connection e4 : OwnedBy connect 'letter' to 'writer' { :>> standing = Standing::assumed; }
	connection e5 : UsedBy connect 'rules' to 'app' { :>> standing = Standing::assumed; :>> carries = "what is owed and why"; }
	connection e6 : UsedBy connect 'writer' to 'app' { :>> standing = Standing::assumed; :>> carries = "case facts"; }
	connection f1 : RelatedFrom connect 'tenancy' to 'case' { :>> standing = Standing::assumed; :>> verb = "is about"; :>> many = "n-1"; }
	connection f2 : RelatedFrom connect 'deposit' to 'tenancy' { :>> standing = Standing::assumed; :>> verb = "has"; :>> many = "1-1"; }
	connection f3 : RelatedFrom connect 'letter' to 'case' { :>> standing = Standing::assumed; :>> verb = "sends"; :>> many = "1-n"; }
	connection g01 : Wants connect 'tenant' to 'g3' { :>> standing = Standing::assumed; }
	connection g02 : Serves connect 'dispute' to 'g3' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection g03 : Serves connect 'dispute' to 'g1' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection g04 : Serves connect 'claim' to 'g1' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection g06 : Changes connect 'dispute' to 'case' { :>> standing = Standing::assumed; :>> effect = "asked > disputed"; :>> brings = "disputed"; }
	connection g08 : Changes connect 'paid' to 'case' { :>> standing = Standing::assumed; :>> effect = "asked, disputed, in court > closed"; :>> brings = "closed"; }
	connection g09 : Does connect 'tenant' to 'dispute' { :>> standing = Standing::assumed; }
	connection g10 : Does connect 'tenant' to 'claim' { :>> standing = Standing::assumed; }
	connection g12 : Changes connect 'tell' to 'evidence' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection g13 : OwnedBy connect 'evidence' to 'app' { :>> standing = Standing::assumed; }
	connection g14 : UsedBy connect 'app' to 'writer' { :>> standing = Standing::assumed; :>> carries = "letter sent"; }
	connection g15 : Serves connect 'paid' to 'g1' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection h01 : Performs connect 'writer' to 'send' { :>> standing = Standing::assumed; }
	connection h03 : Performs connect 'app' to 'dispute' { :>> standing = Standing::assumed; }
	connection h04 : Performs connect 'app' to 'claim' { :>> standing = Standing::assumed; }
	connection h05 : Performs connect 'app' to 'paid' { :>> standing = Standing::assumed; }
	connection h06 : Does connect 'landlord' to 'reply' { :>> standing = Standing::assumed; }
	connection h07 : Tells connect 'dispute' to 'scheme' { :>> standing = Standing::assumed; }
	connection h08 : RelatedFrom connect 'evidence' to 'case' { :>> standing = Standing::assumed; :>> verb = "is backed by"; :>> many = "1-n"; }
	connection h09 : OwnedBy connect 'rule' to 'rules' { :>> standing = Standing::assumed; }
	connection h10 : ReadBy connect 'evidence' to 'claim' { :>> standing = Standing::assumed; }
	connection h11 : ReadBy connect 'evidence' to 'dispute' { :>> standing = Standing::assumed; }
	connection h12 : ReadBy connect 'tenancy' to 'claim' { :>> standing = Standing::assumed; }
	connection h13 : RelatedFrom connect 'case' to 'rule' { :>> standing = Standing::assumed; :>> verb = "judges"; :>> many = "n-n"; }
	connection h14 : LeadsTo connect 'tell' to 'look' { :>> standing = Standing::assumed; }
	connection h15 : LeadsTo connect 'look' to 'assess' { :>> standing = Standing::assumed; }
	connection h16 : Performs connect 'rules' to 'look' { :>> standing = Standing::assumed; }
	connection h17 : Changes connect 'look' to 'deposit' { :>> standing = Standing::assumed; :>> effect = "sets property"; }
	connection h18 : Does connect 'scheme' to 'look' { :>> standing = Standing::assumed; }
	connection h19 : Changes connect 'assess' to 'deadline' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection h20 : OwnedBy connect 'deadline' to 'rules' { :>> standing = Standing::assumed; }
	connection h21 : RelatedFrom connect 'deadline' to 'case' { :>> standing = Standing::assumed; :>> verb = "must meet"; :>> many = "1-n"; }
	connection h22 : ReadBy connect 'deadline' to 'warn' { :>> standing = Standing::assumed; }
	connection h23 : Tells connect 'warn' to 'tenant' { :>> standing = Standing::assumed; }
	connection h24 : Performs connect 'app' to 'warn' { :>> standing = Standing::assumed; }
	connection h25 : LeadsTo connect 'warn' to 'dispute' { :>> standing = Standing::assumed; :>> onlyIf = "the case is asked and the deposit is protected"; }
	connection h26 : Changes connect 'claim' to 'pack' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection h27 : OwnedBy connect 'pack' to 'app' { :>> standing = Standing::assumed; }
	connection h28 : RelatedFrom connect 'pack' to 'case' { :>> standing = Standing::assumed; :>> verb = "ends in"; :>> many = "1-n"; }
	connection i01 : Changes connect 'file' to 'case' { :>> standing = Standing::assumed; :>> effect = "asked, disputed > in court"; :>> brings = "in court"; }
	connection i02 : Does connect 'tenant' to 'file' { :>> standing = Standing::assumed; }
	connection i03 : LeadsTo connect 'claim' to 'file' { :>> standing = Standing::assumed; }
	connection i04 : Tells connect 'file' to 'court' { :>> standing = Standing::assumed; }
	connection i05 : ReadBy connect 'pack' to 'file' { :>> standing = Standing::assumed; }
	connection i06 : Performs connect 'app' to 'file' { :>> standing = Standing::assumed; }
	connection i07 : Serves connect 'file' to 'g1' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection i08 : Changes connect 'drop' to 'case' { :>> standing = Standing::assumed; :>> effect = "open, asked, disputed, in court > closed"; :>> brings = "closed"; }
	connection i09 : Does connect 'tenant' to 'drop' { :>> standing = Standing::assumed; }
	connection i10 : Performs connect 'app' to 'drop' { :>> standing = Standing::assumed; }
	connection i11 : Serves connect 'drop' to 'g3' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }
	connection i12 : Does connect 'tenant' to 'record' { :>> standing = Standing::assumed; }
	connection i13 : Performs connect 'app' to 'record' { :>> standing = Standing::assumed; }
	connection i14 : LeadsTo connect 'reply' to 'record' { :>> standing = Standing::assumed; }
	connection i15 : Changes connect 'record' to 'letter' { :>> standing = Standing::assumed; :>> effect = "sent > answered"; :>> brings = "answered"; }
	connection i16 : LeadsTo connect 'record' to 'paid' { :>> standing = Standing::assumed; :>> onlyIf = "the landlord agrees"; }
	connection i17 : LeadsTo connect 'record' to 'dispute' { :>> standing = Standing::assumed; :>> onlyIf = "the landlord refuses and the deposit is protected"; }
	connection i18 : LeadsTo connect 'record' to 'claim' { :>> standing = Standing::assumed; :>> onlyIf = "the landlord refuses and the 30-day rule was broken"; }
	connection i19 : Tells connect 'reply' to 'tenant' { :>> standing = Standing::assumed; }
	connection i20 : LeadsTo connect 'send' to 'silence' { :>> standing = Standing::assumed; }
	connection i21 : Tells connect 'silence' to 'tenant' { :>> standing = Standing::assumed; }
	connection i22 : LeadsTo connect 'silence' to 'dispute' { :>> standing = Standing::assumed; :>> onlyIf = "the deposit is protected"; }
	connection i23 : LeadsTo connect 'silence' to 'claim' { :>> standing = Standing::assumed; :>> onlyIf = "the 30-day rule was broken"; }
	connection i24 : Performs connect 'app' to 'silence' { :>> standing = Standing::assumed; }
	connection i25 : ReadBy connect 'letter' to 'silence' { :>> standing = Standing::assumed; }
	connection i26 : LeadsTo connect 'dispute' to 'claim' { :>> standing = Standing::assumed; :>> onlyIf = "the landlord won't take part, or the scheme's time limit has passed"; }
	connection i27 : LeadsTo connect 'dispute' to 'decide' { :>> standing = Standing::assumed; }
	connection i28 : LeadsTo connect 'file' to 'decide' { :>> standing = Standing::assumed; }
	connection i29 : LeadsTo connect 'decide' to 'paid' { :>> standing = Standing::assumed; :>> onlyIf = "the tenant wins"; }
	connection i30 : LeadsTo connect 'decide' to 'drop' { :>> standing = Standing::assumed; :>> onlyIf = "the tenant loses"; }
	connection i31 : Does connect 'tenant' to 'decide' { :>> standing = Standing::assumed; }
	connection i32 : Performs connect 'app' to 'decide' { :>> standing = Standing::assumed; }
	connection i33 : Changes connect 'decide' to 'case' { :>> standing = Standing::assumed; :>> effect = "sets property"; }
	connection i34 : ReadBy connect 'deduct' to 'assess' { :>> standing = Standing::assumed; }
	connection i35 : Changes connect 'tell' to 'deduct' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection i36 : OwnedBy connect 'deduct' to 'app' { :>> standing = Standing::assumed; }
	connection i37 : RelatedFrom connect 'deduct' to 'case' { :>> standing = Standing::assumed; :>> verb = "argues about"; :>> many = "1-n"; }
	connection i38 : Changes connect 'assess' to 'case' { :>> standing = Standing::assumed; :>> effect = "sets property"; }
	connection i39 : ReadBy connect 'tenancy' to 'assess' { :>> standing = Standing::assumed; }
	connection i40 : Changes connect 'tell' to 'contact' { :>> standing = Standing::assumed; :>> effect = "makes it"; }
	connection i41 : OwnedBy connect 'contact' to 'app' { :>> standing = Standing::assumed; }
	connection i42 : RelatedFrom connect 'contact' to 'case' { :>> standing = Standing::assumed; :>> verb = "involves"; :>> many = "1-n"; }
	connection i43 : ReadBy connect 'contact' to 'send' { :>> standing = Standing::assumed; }
	connection i44 : ReadBy connect 'contact' to 'warn' { :>> standing = Standing::assumed; }
	connection i45 : Does connect 'lawyer' to 'review' { :>> standing = Standing::assumed; }
	connection i46 : Performs connect 'rules' to 'review' { :>> standing = Standing::assumed; }
	connection i47 : Changes connect 'review' to 'rule' { :>> standing = Standing::assumed; :>> effect = "sets property"; }
	connection i48 : Serves connect 'review' to 'g2' { :>> standing = Standing::assumed; :>> sign = Sign::helps; }

	part R1 : Rule { :>> text = "The landlord has 30 days from receiving the deposit to protect it and give the required information."; :>> source = "Shelter Legal and GOV.UK, tenancy deposit protection"; :>> passes = "Paid 1 March, protected 20 March"; :>> fails = "Paid 1 March, protected 15 April"; }
	connection R1_1 : About connect R1 to 'deposit';
	connection R1_2 : About connect R1 to 'assess';
	part R2 : Rule { :>> text = "If that was not done, a court can order one to three times the deposit, per tenancy."; :>> source = "NRLA guide, Housing Act 2004 s.213-214"; :>> passes = "Never protected, deposit £1,000: ask for £1,000 to £3,000"; :>> fails = "Protected and informed on time: no penalty"; }
	connection R2_1 : About connect R2 to 'assess';
	connection R2_2 : About connect R2 to 'claim';
	part R3 : Rule { :>> text = "Scheme dispute resolution is free, and both sides must agree to it. If one refuses, only court is left."; :>> source = "GOV.UK disputes page, scheme pages"; :>> passes = "Both agree: the scheme decides"; :>> fails = "Landlord refuses: go to court"; }
	connection R3_1 : About connect R3 to 'dispute';
	connection R3_2 : About connect R3 to 'scheme';
	part R4 : Rule { :>> text = "A scheme can set a time limit after the tenancy ends. One TDS leaflet says three months; it differs per scheme."; :>> source = "GOV.UK disputes page, scheme pages"; :>> passes = "Dispute opened 2 months after the end"; :>> fails = "Dispute opened 5 months after the end at a 3-month scheme"; }
	connection R4_1 : About connect R4 to 'deadline';
	connection R4_2 : About connect R4 to 'warn';
	connection R4_3 : About connect R4 to 'dispute';
	part R5 : Rule { :>> text = "Issuing a court claim is reserved to authorised people and the tenant themselves. The app prepares the pack; the tenant files it."; :>> source = "Legal Services Act 2007 s.12 and Schedule 2"; :>> passes = "Tenant downloads the pack and files it"; :>> fails = "The app files the claim for the tenant"; }
	connection R5_1 : About connect R5 to 'claim';
	connection R5_2 : About connect R5 to 'pack';
	part Q1 : Question { :>> text = "Does the landlord get a page to answer on, or only a letter?"; :>> assumed = "Only a letter; the tenant types in the reply"; }
	connection Q1_1 : About connect Q1 to 'landlord';
	connection Q1_2 : About connect Q1 to 'reply';
	part Q2 : Question { :>> text = "How long do we keep a case after it closes?"; :>> assumed = "Six years, then delete"; }
	connection Q2_1 : About connect Q2 to 'case';
	connection Q2_2 : About connect Q2 to 'evidence';
	part Q3 : Question { :>> text = "Who checks that our legal texts are right, and how often?"; :>> assumed = "A housing lawyer, before launch and every six months"; }
	connection Q3_1 : About connect Q3 to 'claim';
	connection Q3_2 : About connect Q3 to 'pack';
	part Q4 : Question { :>> text = "Is it free for tenants?"; :>> assumed = "Free"; }
	connection Q4_1 : About connect Q4 to 'g3';
	connection Q4_2 : About connect Q4 to 'tenant';
	part Q5 : Question { :>> text = "What is the last day to file each kind of court claim?"; :>> assumed = "Unknown: the app says so and points to free advice until a lawyer answers"; }
	connection Q5_1 : About connect Q5 to 'claim';
	connection Q5_2 : About connect Q5 to 'deadline';
	part R6 : Rule { :>> text = "Only homes in England let on an assured shorthold or assured tenancy. Lodgers are turned away with a link to advice."; :>> source = "assumed: to be checked by the housing lawyer (Q3)"; :>> passes = "Flat in Leeds with a private landlord"; :>> fails = "Room in the home of the landlord"; }
	connection R6_1 : About connect R6 to 'tell';
	connection R6_2 : About connect R6 to 'tenancy';
}
