// Chaque scène : largeur, hauteur (pixels exportés), échelle, dessin, options.
const BLEU="#2340ff",CORAIL="#ff3d5a",SOLEIL="#ffc914";
const pose=(c,f,x,y,k,P,o)=>{c.save();c.translate(x,y);c.scale(k,k);f(c,P,o);c.restore()};
function regard2(c){c.save();c.translate(0,0);c.scale(2.7,2.7);regard(c);c.restore()}
function eclair(c){const z=[[640,-60],[430,330],[560,300],[400,680],[790,220],[620,250],[760,-40]];const b=[];for(let i=0;i<z.length;i++){const a=z[i],e=z[(i+1)%z.length];for(let k=0;k<7;k++){const t=k/7;b.push([a[0]+(e[0]-a[0])*t+(k?rr(-9,9):0),a[1]+(e[1]-a[1])*t+(k?rr(-9,9):0)])}}
 c.lineJoin="miter";poly(c,b);c.strokeStyle="#fff";c.lineWidth=46;c.stroke();c.strokeStyle=INK;c.lineWidth=14;c.fillStyle=INK;c.fill();c.stroke();c.save();poly(c,b);c.clip();for(let i=0;i<30;i++){const k=i%3,a=[[690,-20,480,330],[600,290,470,560],[760,230,560,480]][k],t=rr(0,.55),u=t+rr(.2,.45),d=rr(-34,34);brush(c,[[a[0]+(a[2]-a[0])*t+d,a[1]+(a[3]-a[1])*t],[a[0]+(a[2]-a[0])*(t+u)/2+d+rr(-3,3),a[1]+(a[3]-a[1])*(t+u)/2],[a[0]+(a[2]-a[0])*u+d,a[1]+(a[3]-a[1])*u]],rr(3,10),{color:"#fff",a:.1,b:.7})}c.restore();
 [[400,680,250,760,180,730],[400,680,430,800,380,880],[430,330,300,380,210,350]].forEach(([a,e,f,g,h,i])=>{brush(c,[[a,e],[(a+f)/2+14,(e+g)/2-20],[f,g],[h,i]],16,{a:.05,b:.8})});splat(c,410,690,150,60);splat(c,620,120,300,50)}
const pluie=(c,W,H)=>{for(let i=0;i<90;i++){const x=rr(-50,W+200),y=rr(-200,H),l=rr(120,420);brush(c,[[x,y],[x-l*.13,y+l*.5],[x-l*.26,y+l]],rr(2,6),{a:.2,b:.7,color:i%4?INK:"#fff"})}};
const SC={
 defi:[1080,960,1,c=>{seed=3;flash(c,800,480,380,1600,240,{w:9});pose(c,renard2,335,70,.96,NB)},{fond:1}],
 duel:[720,720,1,c=>{c.fillStyle=INK;c.fillRect(0,0,800,800);seed=5;flash(c,360,310,270,900,130,{w:7,color:"#fff"});pose(c,demon2,82,40,.56,NBO)},{fond:1}],
 rapide:[720,720,1,c=>{seed=9;tone(c,[[0,0],[720,0],[720,720],[0,720]],(x,y)=>Math.max(0,(y-150)/560)*.85,15,INK,false);c.save();c.translate(-120,30);eclair(c);c.restore()},{fond:1}],
 regard:[1053,420,1,c=>{regard2(c);tone(c,[[0,250],[1053,250],[1053,420],[0,420]],(x,y)=>Math.max(0,(y-270)/210),13,INK,false)},{fond:1,flou:1}],
 juste:[1080,1360,1,c=>{c.fillStyle=BLEU;c.fillRect(0,0,1080,1360);seed=8;flash(c,540,740,430,1900,130,{w:14,color:"#5f75ff"});tone(c,[[0,960],[1080,960],[1080,1360],[0,1360]],(x,y)=>(y-960)/420,24,"#fff",false);seed=6;eclat(c,540,720,470,740,50,INK,1.05,1.25);seed=6;eclat(c,540,720,446,690,50,SOLEIL,1.05);seed=31;eclat(c,540,720,330,500,44,"#fff",1.05);pose(c,renard2,60,260,.95,FEU);splat(c,150,1080,190,60,SOLEIL);splat(c,960,300,190,60,"#fff")},{fond:1,couleur:1}],
 faux:[1080,1000,1,c=>{c.fillStyle="#fff";c.fillRect(0,0,1080,1000);seed=14;for(let i=0;i<120;i++){const x=i*9.2+rr(-4,4);brush(c,[[x,-20],[x+rr(-4,4),200],[x+rr(-8,8),rr(260,620)]],rr(4,11),{a:.02,b:.9})}tone(c,[[0,560],[1080,560],[1080,1000],[0,1000]],(x,y)=>(y-560)/520,15,INK,false);pose(c,renard2,90,130,.9,NB,{fele:1,vent:-.4,seed:43});seed=15;pluie(c,1080,1000)},{fond:1}],
 versus:[1080,1500,1,c=>{const a=[[-20,-20],[1100,-20],[1100,600],[-20,880]],b=[[-20,908],[1100,628],[1100,1520],[-20,1520]];clip(c,a,()=>{seed=3;flash(c,560,360,380,1700,230,{w:9});pose(c,renard2,60,-10,.92,NB)},false);clip(c,b,()=>{c.fillStyle=INK;c.fillRect(0,500,1080,1000);seed=5;flash(c,560,1130,400,1700,150,{w:8,color:"#fff"});pose(c,demon2,90,740,.92,NBO)},false);regle(c,a.slice(2),10);regle(c,b.slice(0,2),8)},{fond:1}],
 victoire:[1080,1360,1,c=>{c.fillStyle=CORAIL;c.fillRect(0,0,1080,1360);seed=12;flash(c,540,760,300,2100,70,{w:34,color:SOLEIL});tone(c,[[0,960],[1080,960],[1080,1360],[0,1360]],(x,y)=>(y-960)/460,26,"#fff",false);seed=16;eclat(c,540,740,480,740,42,INK,1.08,1.25);seed=16;eclat(c,540,740,456,690,42,BLEU,1.08);pose(c,renard2,40,240,1,OR);splat(c,160,420,220,70,"#fff");splat(c,940,1100,220,70,SOLEIL)},{fond:1,couleur:1}],
 defaite:[1080,1100,1,c=>{c.fillStyle=INK;c.fillRect(0,0,1080,1100);seed=5;flash(c,540,560,440,1700,150,{w:9,color:"#fff"});pose(c,demon2,40,160,1,NBO)},{fond:1}],
 couverture:[1080,1240,1,c=>{seed=3;flash(c,560,640,470,1900,250,{w:10});pose(c,renard2,50,150,1.05,NB)},{fond:1}],
};
Object.entries(MASQUES).forEach(([k,f])=>SC["masque_"+k]=[320,320,1,c=>{const z=k==="kitsune"?[.36,-24,-4]:k==="oni"?[.33,-4,18]:[.35,-14,4];pose(c,f,z[1],z[2],z[0]);},{flou:1}]);
// Onomatopées tracées trait par trait : ドン (« boum ») et ガーン (le choc).
const KANA={
 do:[[[110,20],[104,200],[114,385],74],[[128,150],[196,184],[262,246],64],[[214,54],[232,84],[246,116],42],[[276,34],[294,64],[308,96],42]],
 n:[[[16,84],[80,116],[136,164],62],[[40,372],[200,300],[336,92],78]],
 ga:[[[18,130],[150,112],[272,100],[266,250],[232,366],[168,340],66],[[150,12],[136,190],[28,384],70],[[270,14],[288,42],[300,70],38],[[326,0],[344,28],[356,56],38]],
 long:[[[14,206],[160,192],[306,200],72]],
 bang:[[[66,6],[58,140],[46,272],82],[[34,352],[52,350],[72,352],50]],
};
function coup(p,w,fin=.3){const z=spline(p,false,5),n=z.length,A=[],B=[],q=noise();for(let i=0;i<n;i++){const a=z[Math.max(0,i-1)],b=z[Math.min(n-1,i+1)],l=Math.hypot(b[0]-a[0],b[1]-a[1])||1,t=i/(n-1),e=w/2*(t<.12?.72+.28*t/.12:1-(1-fin)*Math.pow((t-.12)/.88,1.7))*(1+.05*q(i*.12));A.push([z[i][0]-(b[1]-a[1])/l*e,z[i][1]+(b[0]-a[0])/l*e]);B.push([z[i][0]+(b[1]-a[1])/l*e,z[i][1]-(b[0]-a[0])/l*e])}return A.concat(B.reverse())}
function onomatopee(c,signes,fond){c.lineJoin="round";[0,1,2].forEach(passe=>{seed=19;for(const[k,x,y,e,rot]of signes){c.save();c.translate(x,y);c.rotate(rot);c.scale(e,e);for(const t of KANA[k]){const p=t.slice(0,-1),w=t[t.length-1],q=coup(p,w,k==="long"?.8:.34);poly(c,q);if(passe<2){c.strokeStyle=passe?INK:"#fff";c.lineWidth=passe?34:74;c.stroke();continue}c.fillStyle=fond;c.fill();c.save();poly(c,q);c.clip();const S=seed;sec(c,p.slice(-2).length>1?p:p,w*.8,INK,5);seed=S;c.restore();poly(c,q);c.globalAlpha=1}c.restore()}})}
SC.son_don=[720,420,1,c=>onomatopee(c,[["do",60,60,.78,-.1],["n",330,30,.78,-.06],["bang",604,34,.8,.1]],CORAIL),{couleur:1}];
SC.son_gan=[760,420,1,c=>onomatopee(c,[["ga",50,30,.72,-.06],["long",300,60,.66,.05],["n",484,60,.72,.1]],"#fff"),{}];

// Icônes : au pinceau elles aussi. Android les teinte, seule la forme compte.
const trait=(c,p,w=9)=>brush(c,p,w,{a:.12,b:.18,rough:.08});
SC.icone_accueil=[96,96,1,c=>{trait(c,[[8,50],[30,28],[49,11]],11);trait(c,[[46,11],[68,29],[89,51]],11);trait(c,[[21,46],[20,66],[22,86]],10);trait(c,[[76,46],[77,68],[75,87]],10);trait(c,[[19,85],[48,87],[78,85]],10);trait(c,[[49,56],[48,70],[49,84]],15)},{flou:1}];
SC.icone_duels=[96,96,1,c=>{trait(c,[[10,8],[38,42],[70,72]],12);trait(c,[[86,8],[58,42],[26,72]],12);trait(c,[[58,84],[70,72],[84,60]],9);trait(c,[[38,84],[26,72],[12,60]],9);trait(c,[[70,72],[80,80],[89,89]],11);trait(c,[[26,72],[16,80],[7,89]],11)},{flou:1}];
SC.icone_classement=[96,96,1,c=>{for(const p of[[[7,52],[20,50],[33,52],[32,70],[34,89],[20,90],[7,88],[8,70]],[[37,14],[48,11],[61,14],[60,50],[61,89],[48,90],[36,89],[38,50]],[[65,36],[78,34],[90,37],[89,60],[90,88],[78,90],[65,89],[66,60]]]){closed(c,p,INK)}},{flou:1}];
SC.icone_profil=[96,96,1,c=>{const m=[[12,8],[28,22],[48,25],[68,22],[84,8],[86,34],[78,58],[62,78],[48,90],[34,78],[18,58],[10,34]];closed(c,m,INK);c.globalCompositeOperation="destination-out";trait(c,[[24,42],[34,43],[43,52]],9);trait(c,[[72,42],[62,43],[53,52]],9);trait(c,[[42,72],[48,76],[54,72]],7);c.globalCompositeOperation="source-over"},{flou:1}];
SC.icone_app=[432,432,1,c=>pose(c,renard2,42,48,.33,FEU),{couleur:1}];
// iOS veut un carré plein, sans transparence, et arrondit lui-même les coins.
SC.icone_ios=[1024,1024,1,c=>{c.fillStyle=SOLEIL;c.fillRect(0,0,1024,1024);pose(c,renard2,12,78,.96,FEU)},{fond:1,couleur:1,brut:1}];
