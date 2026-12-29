type Delivery = { value: Record<string, unknown>; delivered: () => void };

export class PromptInput implements AsyncIterableIterator<any> {
  private items: Delivery[] = [];
  private waiter: ((result: IteratorResult<any>) => void) | undefined;
  private last: Delivery | undefined;
  private ended = false;

  push(value: Record<string, unknown>): Promise<void> {
    if (this.ended) return Promise.resolve();
    return new Promise((delivered) => {
      this.items.push({ value, delivered });
      this.flush();
    });
  }

  end() {
    this.ended = true;
    this.last?.delivered();
    for (const item of this.items.splice(0)) item.delivered();
    this.flush();
  }

  next(): Promise<IteratorResult<any>> {
    this.last?.delivered();
    this.last = undefined;
    return new Promise((resolve) => {
      this.waiter = resolve;
      this.flush();
    });
  }

  [Symbol.asyncIterator]() { return this; }

  private flush() {
    if (!this.waiter || (!this.items.length && !this.ended)) return;
    const waiter = this.waiter;
    this.waiter = undefined;
    this.last = this.items.shift();
    waiter(this.last ? { value: this.last.value, done: false } : { value: undefined, done: true });
  }
}
