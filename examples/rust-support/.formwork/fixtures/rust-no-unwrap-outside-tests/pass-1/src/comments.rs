// value.unwrap() in a line comment
/// value.unwrap() in outer documentation
//! value.unwrap() in inner documentation
/** value.unwrap() in block documentation */
/*! value.unwrap() in inner block documentation */
pub fn handled(value: Option<u32>) -> u32 {
    value.unwrap_or_default()
}
