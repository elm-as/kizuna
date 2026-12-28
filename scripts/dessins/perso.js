// Personnages, deuxième version : cheveux portés par un champ de vent, visage de trois quarts, encre qui bave.
const TAU=Math.PI*2;
function bruit2(n=97){const g=new Float32Array(n*n);for(let i=0;i<g.length;i++)g[i]=rnd()*2-1;const at=(x,y)=>g[((y%n+n)%n)*n+((x%n+n)%n)];return(x,y)=>{const i=Math.floor(x),j=Math.floor(y),f=x-i,h=y-j,u=f*f*(3-2*f),v=h*h*(3-2*h);return(at(i,j)*(1-u)+at(i+1,j)*u)*(1-v)+(at(i,j+1)*(1-u)+at(i+1,j+1)*u)*v}}
// Une mèche suit le vent, puis se divise : la touffe partage un seul contour.
function suivre(champ,x,y,len,dev=0,inertie=.8){const st=6,n=(len/st)|0,s=[[x,y]];let a=champ(x,y)+dev;for(let i=0;i<n;i++){const b=champ(x,y)+dev*(1-i/n);let d=b-a;d=Math.atan2(Math.sin(d),Math.cos(d));a+=d*(1-inertie);x+=Math.cos(a)*st;y+=Math.sin(a)*st;s.push([x,y])}return s}
const effile=(w,root)=>t=>w*(t<.3?root+(1-root)*Math.sin(t/.3*1.57):Math.pow(1-(t-.3)/.7,.9));
function touffe(c,champ,x,y,len,w,P,o={}){const L=[],s=suivre(champ,x,y,len,o.dev||0);L.push([s,effile(w,o.root??.3)]);const n=o.fils??3;for(let i=0;i<n;i++){const t0=rr(.12,.5),k=(s.length*t0)|0,sd=rnd()<.5?-1:1,p=s[k],q=s[Math.min(k+1,s.length-1)],A=Math.atan2(q[1]-p[1],q[0]-p[0]),m=sd*w*rr(.1,.3);L.push([suivre(champ,p[0]-Math.sin(A)*m,p[1]+Math.cos(A)*m,len*(1-t0)*rr(.55,1.02),sd*rr(.12,.5)),effile(w*rr(.3,.6),.25)])}
 if(P.edge)L.forEach(([q,f])=>{if(q.length>3)ribbon(c,q,t=>f(t)+P.ew*2*(1-t*.75),P.edge,.12)});L.forEach(([q,f])=>{if(q.length>3)ribbon(c,q,f,P.hair,.08)});
 if(P.ombre)L.forEach(([q,f],i)=>{if(q.length>8)ribbon(c,q.slice(0,(q.length*.55)|0).map(([a,b])=>[a+f(.3)*.12,b+f(.3)*.18]),t=>f(.3)*.42*(1-t),P.ombre,.3)});
 // reflet : des traits serrés dans une bande de lumière, rien ailleurs
 const N=(o.reflet??1)*w/6|0;for(let i=0;i<N;i++){const off=rr(-.36,.36),a=rr(.16,.3),b=a+rr(.1,.34),q=[];for(let j=(a*s.length)|0;j<b*s.length;j++){const u=s[j+1]||s[j],d=s[j],l=Math.hypot(u[0]-d[0],u[1]-d[1])||1,m=off*effile(w,.3)(j/s.length);q.push([d[0]-(u[1]-d[1])/l*m,d[1]+(u[0]-d[0])/l*m])}if(q.length>3)ribbon(c,q,t=>rr(.7,1.3)*(P.hw||2.4)*Math.sin(Math.PI*Math.min(1,t*1.05)),P.reflet,.4)}
 return s}
function poils(c,pts,dir,len,w,fill,o={}){const s=spline(pts,false,o.pas||16);s.forEach(([x,y],i)=>{const a=dir+rr(-.3,.3)+(o.tourne||0)*(i/s.length),l=len*rr(.6,1.25);const q=[[x,y],[x+Math.cos(a)*l*.5+rr(-3,3),y+Math.sin(a)*l*.5],[x+Math.cos(a+.25)*l,y+Math.sin(a+.25)*l]];const W=WARP;WARP=null;const z=spline(q,false,4);ribbon(c,z,t=>(w+(o.ew||5))*Math.pow(1-t,.7),INK,.15);ribbon(c,z,t=>w*Math.pow(1-t,.9),fill,.1);WARP=W})}
function sec(c,p,w,color,n=9){const s=spline(p,false,4);for(let i=0;i<n;i++){const o=(i/(n-1)-.5)*w,a=rr(0,.3),b=rr(.55,1);const q=s.slice((s.length*a)|0,(s.length*b)|0).map((v,j,A)=>{const u=A[Math.min(j+1,A.length-1)],d=A[Math.max(j-1,0)],l=Math.hypot(u[0]-d[0],u[1]-d[1])||1;return[v[0]-(u[1]-d[1])/l*o,v[1]+(u[0]-d[0])/l*o]});if(q.length>4)ribbon(c,q,t=>w/n*rr(.7,1.7)*pr(.1,.5)(t),color,.5)}}

const NB={hair:INK,edge:"#fff",ew:3.2,reflet:"#fff",peau:"#fff",marque:INK,tissu:"#fff",tissu2:INK,pli:INK,manteau:INK,manteau2:"#fff",iris:"#fff",ombreF:INK,couleur:false};
const FEU={hair:"#ff3d5a",ombre:"#c3163c",edge:INK,ew:4,reflet:"#ffd0c9",peau:"#fffaf0",ombreP:"#c9cffa",marque:"#e3173e",tissu:"#2f4bff",tissu2:"#1a2bb8",pli:"#0f1a86",manteau:"#17143a",manteau2:"#4d5af0",iris:"#ffc914",ombreF:"#6b78ea",couleur:true};
const OR={...FEU,hair:"#ffc21a",ombre:"#e98a00",reflet:"#fffbe0",ombreP:"#ffd2bf",tissu:"#ff3d5a",tissu2:"#c3163c",pli:"#8c0d2c",iris:"#2f4bff",ombreF:"#ef8d5a"};

function etoffe(c,axe,larg,P,o={}){const s=spline(axe,false,5),n=s.length,A=[],B=[],N=noise(),M=noise();for(let i=0;i<n;i++){const a=s[Math.max(0,i-1)],b=s[Math.min(n-1,i+1)],l=Math.hypot(b[0]-a[0],b[1]-a[1])||1,nx=-(b[1]-a[1])/l,ny=(b[0]-a[0])/l,w=larg(i/(n-1))/2;A.push([s[i][0]+nx*w*(1+.16*N(i*.06)),s[i][1]+ny*w*(1+.16*N(i*.06))]);B.push([s[i][0]-nx*w*(1+.2*M(i*.07+9)),s[i][1]-ny*w*(1+.2*M(i*.07+9))])}
 // bout effiloché
 const e=[],a=A[n-1],b=B[n-1],d=s[n-1],p=s[n-6],an=Math.atan2(d[1]-p[1],d[0]-p[0]);if(o.effiloche)for(let i=0;i<=16;i++){const t=i/16,k=i%2?rr(4,14):rr(16,46);e.push([a[0]+(b[0]-a[0])*t+Math.cos(an+rr(-.2,.2))*k,a[1]+(b[1]-a[1])*t+Math.sin(an+rr(-.2,.2))*k])}
 const F=A.concat(e,B.slice().reverse());c.fillStyle=P.tissu;poly(c,F);c.fill();c.save();poly(c,F);c.clip();
 const at=(t,v)=>{const i=Math.min(n-1,(t*(n-1))|0);return[A[i][0]+(B[i][0]-A[i][0])*v,A[i][1]+(B[i][1]-A[i][1])*v]};
 for(let i=0;i<(o.plis||9);i++){let v=rr(.06,.94);const t0=rr(0,.35),t1=rr(.5,1),q=[],dv=rr(-.3,.3);for(let t=t0;t<=t1;t+=.05)q.push(at(t,Math.max(.03,Math.min(.97,v+dv*Math.sin((t-t0)*3)))));if(q.length>3)brush(c,q,i%3==0?rr(14,26):rr(3,8),{color:i%3==0?P.tissu2:P.pli,a:.15,b:.75,dry:i%3==0?3:0})}
 const om=[];for(let t=0;t<=1;t+=.05)om.push(at(t,.95));brush(c,om,larg(.5)*.34,{color:P.tissu2,a:.1,b:.3,dry:6});if(!P.couleur)tone(c,F,(x,y)=>.22,8,INK,false);c.restore();
 [A,B].forEach(q=>brush(c,q,9,{raw:1,a:.05,b:.12}));if(o.effiloche){for(let i=0;i<e.length-1;i++)brush(c,[e[i],[(e[i][0]+e[i+1][0])/2,(e[i][1]+e[i+1][1])/2],e[i+1]],4,{a:.1,b:.1});for(let i=0;i<7;i++){const v=e[(rnd()*e.length)|0],l=rr(20,60);brush(c,[v,[v[0]+Math.cos(an)*l*.5,v[1]+Math.sin(an)*l*.5+rr(-6,6)],[v[0]+Math.cos(an+.2)*l,v[1]+Math.sin(an+.2)*l+rr(-8,8)]],2.4,{a:.1,b:.7})}}}

function boucle(c,p,P,n){closed(c,p,P.tissu);const b=bbox(p);clip(c,p,()=>{for(let i=0;i<n;i++){const t=i/n,y=b[1]+(b[3]-b[1])*(.1+t*.95);brush(c,[[b[0]-10,y-70+rr(-14,14)],[b[0]+(b[2]-b[0])*.28,y-8+rr(-8,8)],[b[0]+(b[2]-b[0])*rr(.45,.6),y+6],[b[0]+(b[2]-b[0])*.82,y-22+rr(-8,8)],[b[2]+10,y-90]],i%4==1?rr(13,22):rr(2.5,6.5),{color:i%4==1?P.tissu2:P.pli,a:rr(.1,.45),b:rr(.35,.8),dry:i%4==1?3:0})}
  brush(c,[[b[0],b[3]-(b[3]-b[1])*.42],[b[0]+(b[2]-b[0])*.3,b[3]-12],[b[0]+(b[2]-b[0])*.6,b[3]-8],[b[2],b[3]-(b[3]-b[1])*.5]],44,{color:P.tissu2,a:.3,b:.3,dry:8});if(!P.couleur)tone(c,p,(x,y)=>Math.max(0,(x-b[0])/(b[2]-b[0])-.35)*.6,8)});outline(c,p,11)}

function renard2(c,P=NB,o={}){seed=o.seed||41;const E={...P};const tourne=o.tourne??1;
 const tete=([x,y])=>{const u=(x-500)/215,f=Math.max(0,1-u*u),m=Math.exp(-(((x-500)/100)**2)-(((y-660)/105)**2));let X=x-tourne*(36*f+34*m),Y=y+7*m-tourne*u*7;const a=-.07*tourne,dx=X-500,dy=Y-560;return[500+dx*Math.cos(a)-dy*Math.sin(a),560+dx*Math.sin(a)+dy*Math.cos(a)]};
 const N=bruit2();const champ=(x,y)=>{const dx=x-478,dy=y-395,r=Math.hypot(dx,dy)||1;let vx=dx/r,vy=dy/r;vx+=.62*(o.vent??1);vy+=-.12;const g=.9*N(x/190,y/190)+.35*N(x/70+9,y/70);const a=Math.atan2(vy,vx)+g*.55+Math.max(0,(r-300)/600)*.6;return a};
 // Pans d'écharpe derrière
 etoffe(c,[[640,830],[760,800],[860,850],[960,800],[1070,830],[1170,770]],t=>70+90*t,P,{effiloche:1,plis:9});
 etoffe(c,[[640,800],[740,730],[850,740],[930,670],[1040,660],[1120,590]],t=>76+64*t,P,{effiloche:1,plis:9});
 // Chevelure de derrière
 const R=[];for(let i=0;i<50;i++){const a=-Math.PI*1.22+Math.PI*1.44*((i*19%50)/49);R.push([490+rr(150,190)*Math.cos(a),405+rr(165,215)*Math.sin(a),a])}
 closed(c,[[300,500],[270,390],[330,270],[440,205],[560,205],[670,270],[730,400],[700,560],[600,690],[390,690]],P.hair);
 R.forEach(([x,y,a])=>{const haut=Math.max(0,-Math.sin(a)),dr=Math.max(0,Math.cos(a));touffe(c,champ,x,y,rr(120,290)+haut*70+dr*130,rr(44,96),P,{fils:4,dev:rr(-.18,.18),root:.45})});
 // Manteau
 const M=[[40,1160],[95,1030],[190,935],[330,880],[480,905],[640,880],[800,930],[905,1010],[980,1160]];closed(c,M,P.manteau);clip(c,M,()=>{[[[110,1160],[190,1020],[330,930]],[[230,1160],[290,1030],[390,940]],[[900,1160],[820,1010],[680,930]],[[780,1160],[730,1040],[640,945]]].forEach((q,i)=>sec(c,q,i%2?34:62,P.manteau2,i%2?6:11));brush(c,[[400,930],[455,1040],[470,1160]],15,{color:P.manteau2,a:.3,b:.2,dry:4});brush(c,[[640,930],[560,1030],[500,1160]],17,{color:P.manteau2,a:.3,b:.2,dry:4});});outline(c,M,10);
 // Écharpe : trois tours qui se chevauchent
 boucle(c,[[306,672],[268,742],[292,820],[380,872],[500,890],[630,868],[716,800],[738,710],[700,640],[560,600],[400,610]],P,7);
 brush(c,[[310,700],[380,776],[490,806],[610,780],[716,690]],60,{color:P.couleur?P.pli:INK,a:.25,b:.25,dry:8});
 boucle(c,[[262,742],[238,812],[270,888],[360,940],[486,962],[620,940],[726,876],[768,780],[752,712],[706,776],[610,836],[486,852],[366,820],[296,764]],P,9);
 // Collerette de poils sous le masque
 WARP=null;const T=p=>p.map(tete);poils(c,T([[300,430],[318,520],[362,612],[420,690]]),2.45,64,24,P.peau,{tourne:-.7,pas:17});poils(c,T([[704,430],[688,524],[640,616],[584,692]]),.65,70,24,P.peau,{tourne:.6,pas:17});
 WARP=tete;const F=[[500,232],[610,240],[692,306],[712,418],[690,520],[636,604],[590,672],[556,728],[504,752],[452,730],[414,674],[364,606],[312,520],[290,418],[310,308],[392,240]];closed(c,F,P.peau);
 clip(c,F,()=>{ if(P.couleur){closed(c,[[640,300],[720,300],[730,450],[690,560],[600,700],[520,770],[556,690],[604,610],[640,520],[628,420]],P.ombreP);closed(c,[[440,700],[500,716],[570,700],[540,760],[460,760]],P.ombreP)}
  const h=P.couleur?P.ombreF:INK;for(let i=0;i<34;i++){const t=i/33,x=702-t*150,y=400+t*330;brush(c,[[x+20,y-26],[x-16+rr(-6,6),y+4],[x-58+rr(-24,14)+t*30,y+rr(16,30)]],rr(2.4,4.4),{color:h,a:.08,b:.85})}
  for(let i=0;i<26;i++){const t=i/25,x=318+t*370;brush(c,[[x,262-Math.sin(t*3.14)*24],[x+rr(-5,5),310],[x+rr(-8,8),336+rr(0,34)]],rr(4,9),{color:P.couleur?P.ombreF:INK,a:.05,b:.85})}
  for(let i=0;i<9;i++)brush(c,[[566+i*4,520+i*18],[556+i*2,548+i*17],[540+i,572+i*14]],rr(2,3.4),{color:h,a:.2,b:.7})});
 // Truffe et museau
 brush(c,[[446,560],[438,600],[448,636]],5,{a:.6,b:.6});brush(c,[[566,566],[574,606],[556,640]],8,{a:.5,b:.6});
 // Regard : la paupière coupe l'iris
 [[1,0],[-1,1000]].forEach(([s,t],k)=>{const X=p=>p.map(([x,y])=>[t+s*x,y]);const e=X([[312,392],[352,390],[414,408],[458,446],[478,484],[430,482],[376,466],[334,434]]);closed(c,e,INK);clip(c,e,()=>{const q=tete([k?584:416,444]);c.save();c.translate(q[0]-3,q[1]);c.fillStyle=P.iris;c.beginPath();c.ellipse(0,0,k?31:27,31,0,0,7);c.fill();c.fillStyle=INK;for(let i=0;i<22;i++){const a=rr(0,TAU);c.save();c.rotate(a);c.fillRect(19,-1,13,2);c.restore()}c.beginPath();c.ellipse(-2,2,6.5,18,.06,0,7);c.fill();c.fillStyle="#fff";c.beginPath();c.ellipse(-10,-4,5,6.5,-.3,0,7);c.fill();c.restore();brush(c,X([[318,398],[366,398],[424,420],[474,474]]),26,{a:.2,b:.2})});
  brush(c,X([[292,374],[338,378],[404,392],[454,430],[486,496]]),21,{a:.45,b:.3,dry:5});brush(c,X([[330,440],[372,476],[430,496],[474,494]]),7,{a:.5,b:.5});brush(c,X([[346,470],[388,496],[430,508]]),3.5,{a:.5,b:.6});
  brush(c,X([[318,350],[372,338],[436,364],[474,412]]),13,{a:.6,b:.55,color:P.marque,dry:3});
  [[322,528,424,528],[338,566,436,556],[366,606,448,586]].forEach(([a,b,d,e],i)=>brush(c,X([[a,b],[(a+d)/2,b+16],[d,e]]),[20,18,14][i],{a:.1,b:.8,color:P.marque,dry:5}))});
 // Flamme du front
 brush(c,[[500,420],[474,372],[492,326],[486,284]],25,{a:.55,b:.6,color:P.marque,dry:2});brush(c,[[504,418],[530,376],[512,334],[522,298]],20,{a:.55,b:.6,color:P.marque});brush(c,[[466,402],[444,366],[454,330]],10,{a:.45,b:.7,color:P.marque});brush(c,[[538,400],[560,366],[552,332]],10,{a:.45,b:.7,color:P.marque});
 const tr=[[458,636],[480,622],[506,626],[534,622],[554,638],[540,664],[508,684],[476,666]];closed(c,tr,INK);brush(c,[[472,640],[488,634],[506,638]],6,{color:"#fff",a:.3,b:.6});
 // Sourire en coin, un croc
 brush(c,[[508,682],[506,702],[470,716],[424,694],[396,650]],9,{a:.15,b:.5});brush(c,[[506,702],[544,718],[590,694],[624,640],[630,622]],10,{a:.15,b:.4});brush(c,[[622,630],[636,622],[642,608]],5,{a:.4,b:.5});closed(c,[[556,706],[574,700],[570,726]],"#fff");outline(c,[[556,706],[574,700],[570,726]],3.4);
 outline(c,F,12,{start:60});brush(c,[[700,440],[684,526],[632,612],[588,682],[552,734]],19,{a:.4,b:.4});
 if(o.fele){brush(c,[[640,250],[612,316],[642,356],[596,420],[628,470],[590,560],[612,612]],13,{a:.15,b:.6});[[612,316,570,340],[642,356,690,372],[596,420,556,410],[628,470,680,500],[590,560,556,566]].forEach(([a,b,d,e])=>brush(c,[[a,b],[(a+d)/2,(b+e)/2+6],[d,e]],7,{a:.1,b:.8}))}
 WARP=null;
 // Frange et mèches de devant
 const ch2=(x,y)=>{const t=(x-300)/400;return 1.95-t*1.0+.55*N(x/120+3,y/150)+Math.max(0,(y-330)/420)*-.5};
 [[352,268],[398,240],[440,222],[486,214],[540,214],[590,228],[640,252],[674,284]].map(p=>tete(p)).forEach(([x,y],i)=>touffe(c,ch2,x,y-26,[210,250,190,268,176,250,226,250][i],[56,66,58,70,54,68,60,54][i],P,{fils:3,root:.2,dev:rr(-.12,.12)}));
 // Oreilles
 WARP=tete;[[[322,312],[262,236],[206,92],[218,44],[290,96],[374,170],[424,226]],[[678,312],[744,232],[806,92],[792,44],[716,96],[626,168],[584,224]]].forEach((e,k)=>{closed(c,e,P.peau);const m=e.map(([x,y])=>[(x-(k?662:344))*.58+(k?668:336),(y-250)*.64+248]);closed(c,m,P.couleur?P.marque:INK);for(let i=0;i<15;i++){const t=i/14,x=(k?708:290)+(k?-1:1)*t*96,y=330-t*30;brush(c,[[x,y],[x+(k?16:-16)+rr(-6,6),y-70],[x+(k?44:-44)+rr(-8,8),y-rr(110,200)]],rr(5,11),{color:P.peau,a:.05,b:.9})}outline(c,e,11);hatch(c,k?[[690,340],[744,240],[790,110],[740,180],[676,300]]:[[440,250],[370,180],[280,110],[352,220],[410,290]],k?1.1:.8,9,3,{color:P.couleur?P.ombreF:INK})});
 WARP=null;
 // Mèches qui enveloppent la base des oreilles
 [[[318,372],[350,322],[392,290],[436,268],[470,256],[410,306],[360,350]],[[682,372],[652,322],[610,290],[566,268],[532,256],[592,306],[642,350]]].forEach((B,k)=>B.map(tete).forEach(([x,y],i)=>touffe(c,champ,x,y+10,rr(105,165),rr(40,60),P,{fils:4,root:.12,dev:k?-.35+rr(-.25,.2):.3+rr(-.2,.25)})));
 for(let i=0;i<20;i++){const t=((i*7)%20)/19,[x,y]=tete([360+t*300,262-Math.sin(t*3.14)*62]);touffe(c,champ,x,y+rr(-16,16),rr(130,310)*(t<.12||t>.88?.5:1),rr(42,78),P,{fils:4,root:.1,dev:-.62+t*.62+rr(-.25,.25)})}
 for(let i=0;i<22;i++){const a=rr(-2.8,.2),q=suivre(champ,490+rr(200,330)*Math.cos(a),400+rr(200,330)*Math.sin(a),rr(110,260));ribbon(c,q,t=>3.2*Math.sin(Math.PI*t)*rr(.8,1.2),INK,.3)}
 if(o.pluie){c.save();for(let i=0;i<60;i++){const x=rr(-50,1100),y=rr(-60,900),l=rr(90,300);brush(c,[[x,y],[x-l*.12,y+l*.5],[x-l*.24,y+l]],rr(1.6,4.2),{a:.2,b:.7,color:i%3?INK:"#fff"})}c.restore()}
}

// L'encre bave : flou léger, bruit du papier, puis seuil. Les angles s'arrondissent, les croisements se bouchent.
function encrer(W,H,ech,dessin,o={}){const S=2,k=document.createElement("canvas");k.width=W*S;k.height=H*S;const c=k.getContext("2d",{willReadFrequently:true});c.scale(S*ech,S*ech);dessin(c);
 const w=W*S,h=H*S,d=c.getImageData(0,0,w,h),n=w*h;let I=new Float32Array(n),A=new Float32Array(n);for(let i=0;i<n;i++){const r=d.data[i*4],g=d.data[i*4+1],b=d.data[i*4+2],a=d.data[i*4+3]/255;A[i]=a;I[i]=a*Math.max(0,Math.min(1,o.couleur?(44-Math.max(r,g,b))/20:1-(r+g+b)/765))}
 const flou=(f,r)=>{const t=new Float32Array(n);for(let p=0;p<2;p++){for(let y=0;y<h;y++){let s=0;const L=y*w;for(let x=-r;x<=r;x++)s+=f[L+Math.max(0,Math.min(w-1,x))];for(let x=0;x<w;x++){t[L+x]=s/(2*r+1);s+=f[L+Math.min(w-1,x+r+1)]-f[L+Math.max(0,x-r)]}}for(let x=0;x<w;x++){let s=0;for(let y=-r;y<=r;y++)s+=t[Math.max(0,Math.min(h-1,y))*w+x];for(let y=0;y<h;y++){f[y*w+x]=s/(2*r+1);s+=t[Math.min(h-1,y+r+1)*w+x]-t[Math.max(0,y-r)*w+x]}}}return f};
 seed=77;const N=bruit2(),G=bruit2(211),r=o.flou||2;flou(I,r);flou(A,r);const st=(v,a,b)=>{v=Math.max(0,Math.min(1,(v-a)/(b-a)));return v*v*(3-2*v)};
 for(let y=0;y<h;y++)for(let x=0;x<w;x++){const i=y*w+x,b=.13*N(x/7,y/7)+.09*N(x/21,y/21+40)+.05*G(x/2.2,y/2.2),e=st(I[i]+b*(I[i]>.02&&I[i]<.98?1:0),.37,.55),a=st(A[i]+b*.6*(A[i]>.02&&A[i]<.98?1:0),.38,.56),j=i*4;let R=255,V=255,B=255;if(o.couleur){const g=1+.05*N(x/90,y/90)+.045*G(x/3,y/3)+.03*N(x/260+5,y/34);R=d.data[j]*g;V=d.data[j+1]*g;B=d.data[j+2]*g;if(d.data[j+3]<8)R=V=B=11}
  d.data[j]=R*(1-e)+11*e;d.data[j+1]=V*(1-e)+10*e;d.data[j+2]=B*(1-e)+13*e;d.data[j+3]=255*Math.max(a,o.fond?1:0)}
 c.putImageData(d,0,0);const z=document.createElement("canvas");z.width=W;z.height=H;const q=z.getContext("2d");q.imageSmoothingQuality="high";q.drawImage(k,0,0,W,H);return z}
