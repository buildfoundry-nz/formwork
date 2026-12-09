const TEXT: &str = "value.unwrap() and // comment-like text";
const RAW: &str = r#"value.unwrap() and /* comment-like text */"#;
const HASHES: &str = r##"value.unwrap() with "# inside the literal"##;
const BYTES: &[u8] = br#"value.unwrap()"#;
const C_TEXT: &CStr = cr#"value.unwrap()"#;
pub const SLASH: char = '/';
pub fn borrow<'a>(value: &'a str) -> &'a str {
    value
}
