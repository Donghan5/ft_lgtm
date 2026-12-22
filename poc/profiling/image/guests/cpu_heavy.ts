// @ts-ignore: decorator
@inline(false)
function spinHot(x: u32): u32 {
  for (let i: u32 = 0; i < 2000000; i++) x = rotl<u32>((x ^ i) * 16777619, 5);
  return x;
}
let x: u32 = 1;
for (let i = 0; i < 100; i++) x = spinHot(x);
console.log(x.toString());
