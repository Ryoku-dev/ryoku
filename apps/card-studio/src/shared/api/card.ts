// What the classic face prints for this machine's card (studio:card:profile, electron/ipc/card.mts),
// a baked design pack's spec (be/design.go) and a received print from `cards list` (be/cards.go
// binderCard). The card area (WP3) fills them in.
export interface CardProfile { [key: string]: unknown }
export interface DesignSpec { [key: string]: unknown }
export interface BinderEntry { id: string; [key: string]: unknown }
