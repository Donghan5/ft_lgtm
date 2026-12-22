class P { constructor(public a: i32, public b: i32) {} }
let keep: P | null = null; let s = 0;
for (let i = 0; i < 1000000; i++) { keep = new P(i, 1); s += keep!.a; }
console.log(s.toString());
