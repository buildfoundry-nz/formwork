/* value.unwrap() in the outer comment
   /* value.unwrap() in a nested comment */
   still outside the nested comment */
pub fn handled(value: Option<u32>) -> u32 {
    value.unwrap_or(0)
}
