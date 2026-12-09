pub fn load(value: Option<u32>) -> u32 {
    value.unwrap() // want: rust-no-unwrap-outside-tests
}
