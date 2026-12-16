// Arrays check every index: the program aborts instead of reading past the end.
const primes: i32[] = [2, 3, 5, 7];
for (let index = 0; index <= primes.length; index++) {
  console.log("prime " + index.toString() + " is " + primes[index].toString());
}
