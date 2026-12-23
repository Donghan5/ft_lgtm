// Allocates 1 MB at a time until the 10 MB memory limit refuses a block and the program aborts.
fn main() {
    let mut chunks: Vec<Vec<u8>> = Vec::new();
    loop {
        chunks.push(vec![1; 1024 * 1024]);
        println!("allocated {} MB so far", chunks.len());
    }
}
