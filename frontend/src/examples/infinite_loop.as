// The sandbox stops the program after 5 seconds and keeps what it printed.
console.log("counting forever");
let count: i32 = 0;
while (true) {
  count++;
  if (count == -1) console.log("wrapped around");
}
