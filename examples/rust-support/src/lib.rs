pub fn render<T>(value: T) -> T
where
    T: Clone,
{
    value
}

pub struct Palette<T>(pub T);
pub enum Tone { Light, Dark }
pub trait Convert { fn convert(self); }

impl<T> Palette<T>
where
    T: Clone,
{
    pub fn get(&self) -> &T { &self.0 }
}

impl Display for Palette<u32> {}

pub type Alias<T> = Option<T>;
pub const LIMIT: usize = 10;
pub static NAME: &str = "palette";
