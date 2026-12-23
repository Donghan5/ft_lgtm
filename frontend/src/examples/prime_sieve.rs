// CPU-heavy work: a sieve of Eratosthenes over three million numbers.
const LIMIT: usize = 3_000_000;

fn sieve(limit: usize) -> Vec<usize> {
    let mut is_prime = vec![true; limit + 1];
    is_prime[..2].fill(false);
    let mut candidate = 2;
    while candidate * candidate <= limit {
        if is_prime[candidate] {
            for multiple in (candidate * candidate..=limit).step_by(candidate) {
                is_prime[multiple] = false;
            }
        }
        candidate += 1;
    }
    (0..=limit).filter(|&n| is_prime[n]).collect()
}

fn main() {
    let primes = sieve(LIMIT);
    let twins = primes.windows(2).filter(|pair| pair[1] - pair[0] == 2).count();

    println!("{} primes up to {LIMIT}", primes.len());
    println!("the largest one is {}", primes[primes.len() - 1]);
    println!("{twins} twin prime pairs (p, p + 2)");
}
