// The vector has moved into the function, so the borrow checker rejects its second use.
fn total(values: Vec<i32>) -> i32 {
    values.iter().sum()
}

fn main() {
    let values = vec![1, 2, 3];
    println!("{}", total(values));
    println!("{}", values.len());
}
