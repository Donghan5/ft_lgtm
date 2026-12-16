// Classes, static types, sorting, generics, strings and typed integers.
class Planet {
  constructor(
    public name: string,
    public mass: f64,
  ) {}

  toString(): string {
    return this.name.padEnd(8) + " " + this.mass.toString().padStart(6);
  }
}

function printSorted(planets: Planet[], title: string, compare: (a: Planet, b: Planet) => i32): void {
  console.log(title);
  const sorted = planets.slice().sort(compare);
  for (let i = 0; i < sorted.length; i++) {
    console.log("  " + sorted[i].toString());
  }
}

function largest<T>(values: T[]): T {
  let result = values[0];
  for (let i = 1; i < values.length; i++) {
    if (values[i] > result) result = values[i];
  }
  return result;
}

const planets: Planet[] = [
  new Planet("Mercury", 0.06),
  new Planet("Venus", 0.82),
  new Planet("Earth", 1.0),
  new Planet("Mars", 0.11),
  new Planet("Jupiter", 317.8),
  new Planet("Saturn", 95.2),
  new Planet("Uranus", 14.5),
  new Planet("Neptune", 17.1),
];

console.log("hello, world\n");
printSorted(planets, "Planets by name", (a, b) => (a.name < b.name ? -1 : 1));
printSorted(planets, "Planets by mass (Earth = 1)", (a, b) => (a.mass < b.mass ? -1 : 1));
console.log("Largest mass: " + largest<f64>(planets.map<f64>((planet) => planet.mass)).toString());

const wrapped: u8 = <u8>(<i32>u8.MAX_VALUE + 1);
console.log("A u8 wraps from 255 to " + wrapped.toString());
