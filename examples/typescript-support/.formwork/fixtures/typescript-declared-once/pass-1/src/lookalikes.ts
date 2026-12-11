// function render() {}
/* class Palette {} */
const text = "function render() {} class Palette {}"
const template = `interface Tone {} ${text}`
const pattern = /enum Mode { Generated }/
const make = function render() {}
const Copy = class Palette {}
type Shape = { render(): void; LIMIT: number }
class Other {
  render() {}
  static LIMIT = 2
}
function outer() {
  const LIMIT = 3
  function nested() {}
}
