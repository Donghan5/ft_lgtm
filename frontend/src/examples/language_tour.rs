// Structs, enums, traits, closures, pattern matching and collections.
use std::collections::BTreeMap;
use std::fmt;

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
enum Kind {
    Rocky,
    Giant,
}

struct Planet {
    name: &'static str,
    mass: f64,
}

impl Planet {
    fn kind(&self) -> Kind {
        match self.mass {
            mass if mass < 10.0 => Kind::Rocky,
            _ => Kind::Giant,
        }
    }
}

impl fmt::Display for Planet {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        write!(f, "{:<8} {:7.2}", self.name, self.mass)
    }
}

fn print_sorted<K: PartialOrd>(planets: &mut [Planet], title: &str, key: impl Fn(&Planet) -> K) {
    planets.sort_by(|a, b| key(a).partial_cmp(&key(b)).expect("keys are comparable"));
    println!("{title}");
    for planet in planets.iter() {
        println!("  {planet}");
    }
}

fn main() {
    let mut planets: Vec<Planet> = [
        ("Mercury", 0.06), ("Venus", 0.82), ("Earth", 1.00), ("Mars", 0.11),
        ("Jupiter", 317.8), ("Saturn", 95.2), ("Uranus", 14.5), ("Neptune", 17.1),
    ]
    .into_iter()
    .map(|(name, mass)| Planet { name, mass })
    .collect();

    println!("hello, world\n");
    print_sorted(&mut planets, "Planets by name", |planet| planet.name);
    print_sorted(&mut planets, "Planets by mass (Earth = 1)", |planet| planet.mass);

    let mut kinds: BTreeMap<Kind, usize> = BTreeMap::new();
    for planet in &planets {
        *kinds.entry(planet.kind()).or_default() += 1;
    }
    println!("{kinds:?}");
}
