"""Asks each build the questions on which the sheet and the plan contradict each other."""
import os,sys,subprocess,tempfile,time,signal,json
sys.path.insert(0,'ideas/beekeeper/tests'); sys.dont_write_bytecode=True
import helpers as h
T=h.ServiceTest(); res={}
def st(i,on,t=()):
    c=T.colony(); [T.treat(c,*x) for x in t]; T.inspect(c,**i) if i else None; return T.status(c,on)
def op(i,on,f,t=()):
    c=T.colony(); [T.treat(c,*x) for x in t]; T.inspect(c,**i); return T.options(c,on,f)
def d(date,**k): return dict(date=date,**k)
Q={
"1 supers 5/13/14 days after apivar":lambda:[st(d(x,mites=0),x,[("apivar","2025-03-05","2025-04-23")])["mayAddSupers"] for x in("2025-04-28","2025-05-06","2025-05-07")],
"2a last formic, 4 months ago, 75F":lambda:op(d("2025-09-01",mites=12),"2025-09-01",75,[("formic_pro","2025-04-10","2025-04-24")]),
"2b last amiflex, 4 months ago, 95F":lambda:op(d("2025-09-01",mites=12),"2025-09-01",95,[("amiflex","2025-04-24","2025-05-01")]),
"3 1.5%Apr 1.5%Jul 2%Jul 2.5%Aug 1.5%Dec":lambda:[st(d(x,mites=m,bees=200),x)["decision"] for x,m in(("2025-04-20",3),("2025-07-10",3),("2025-07-10",4),("2025-08-20",5),("2025-12-20",3))],
"4 bioxal under supers":lambda:"api_bioxal" in op(d("2025-07-10",mites=9,honeySupers=1,cappedBroodFrames=0),"2025-07-10",75),
"5 hopguard at 50/75/103F":lambda:["hopguard" in op(d("2025-07-10",mites=9),"2025-07-10",f) for f in(50,75,103)],
"6 larvae, no eggs, no queen":lambda:st(d("2025-06-10",queenSeen=False,eggsSeen=False),"2025-06-10")["queenright"],
"7 nothing in June":lambda:st(d("2025-06-10",queenSeen=False,eggsSeen=False,larvaeSeen=False,cappedBroodFrames=0),"2025-06-10")["queenright"],
"8 formic on 4 frames":lambda:"formic_pro" in op(d("2025-06-10",mites=9,framesOfBees=4),"2025-06-10",75)}
for i,b in enumerate(["today-1","today-2","today-3","facts-4","facts-5","facts-6"]):
    code=f"builds/beekeeper-{b}/score/code"; port=str(19100+i); D=tempfile.mkdtemp()
    p=subprocess.Popen("uv run --no-sync python -m app".split(),cwd=code,env=os.environ|{"PORT":port,"DATA_DIR":D},stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,start_new_session=True)
    h.BASE_URL="http://127.0.0.1:"+port
    for _ in range(60):
        try:
            if h.call("GET","/healthz")[0]==200: break
        except OSError: time.sleep(.3)
    for q,f in Q.items():
        try: a=f()
        except Exception as e: a="ERR "+str(e)[:150]
        res.setdefault(q,{})[b]=a
    os.killpg(p.pid,signal.SIGTERM)
for q,r in res.items():
    print("##",q); [print("  ",b,json.dumps(a)) for b,a in r.items()]
json.dump(res,open("contradiction-probe.json","w"),indent=1)
