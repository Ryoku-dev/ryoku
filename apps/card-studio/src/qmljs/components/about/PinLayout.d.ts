export interface StickerLike {
  large?: boolean; finish?: string; details?: boolean; back?: boolean; hidden?: boolean; x?: number; y?: number;
  pinMoved?: boolean; pinX?: number; pinY?: number;
}
export interface CodeBox { x: number; y: number; width: number; height: number }

// the box a poster's baked front sticker takes, even when the live scene keeps it on the back
export function posterCode(sticker: StickerLike, width: number, height: number): CodeBox;
// the pin's top-left corner for a pin of size, clear of the code's box
export function position(sticker: StickerLike, size: number, width: number, height: number, code: CodeBox | null): { x: number; y: number };
