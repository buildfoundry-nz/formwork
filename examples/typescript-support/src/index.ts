export function render<T>(value: T): T {
  return value
}

export class Palette<T> {
  constructor(readonly value: T) {}
}

export interface Tone {
  readonly name: string
}

export type Alias<T> = T | string

export enum Mode {
  Light,
  Dark,
}

export namespace Convert {
  export const value = 1
}

export const LIMIT: number = 10
export let current: string = "light"
export var legacy: boolean = false

export const description = `Palette ${LIMIT}: ${current}`
export const pattern = /:\/\/palette[/*]+/gi
