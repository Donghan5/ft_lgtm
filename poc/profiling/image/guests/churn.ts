class Pair { constructor(public a: i32, public b: i32) {} }
let keep: Pair | null = null;
let sum: i64 = 0;
for (let i = 0; i < 1000000; i++) { keep = new Pair(i, 1); sum += keep!.a; }
console.log(sum.toString());
