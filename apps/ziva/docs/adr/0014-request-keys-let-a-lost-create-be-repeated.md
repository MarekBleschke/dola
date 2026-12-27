# Request keys let a create be repeated when its answer is lost

When the connection drops during a save, the client can't know whether Ziva saved. Repeating an edit is harmless, because its revision is old by then. Repeating a create makes a second record. So an operation that makes something new accepts a request key: a text the client makes up for one change and sends in the `Request-Key` header. The key is stored in the same transaction as the change, with the operation, a fingerprint of the content and the IDs of what was made.

- **The same key and content** changes nothing and returns the record as it is now. If it has been deleted since, the answer is 410 and nothing is created. For a day or meal added to a plan, that means the day or meal: while the plan has it, wherever it moved, the answer is the plan as it is now.
- **The same key with other content, or for another operation**, is refused with 409.
- **A change that fails** leaves no key, as its transaction is rolled back.
- **Keys last 30 days.** The next request with a key deletes the expired ones.
- **Without a key**, a request works as before.

[Request keys](../architecture.md#request-keys) says how it is built and how to add an operation.

## Considered Options

- **Look for a similar record before creating**: two recipes may share a name on purpose, and eating the same thing twice in a day is normal.
- **A unique key column on each table**, as grocery lists have for offline changes ([ADR 0006](0006-every-phone-grocery-change-wins.md)): a deleted record takes its key along, so a repeat would create it again, and one request that makes several records doesn't fit.
- **Store the first answer and send it again**: gives the client an old copy, with an old revision, of a record that may have changed or gone.
- **A key in the request body**: some of these operations have no body, and it would mix with the content it is compared by.

## Consequences

- An ID that a key leads to must never be reused, so those tables use `AUTOINCREMENT`. Recipes got it with this decision.
- An update of Ziva that changes what an operation accepts can change its fingerprints. A repeat across that update is then refused, which is safe but needs a look at the library.
- A server from before this decision ignores the header, so a client newer than its server isn't protected.
- Grocery lists keep their own keys. They serve changes that wait on a device for longer than an answer.
- Operations whose names are unique, such as creating a recipe book, need no key: a repeat is refused.
