// Build: goose build goose.goose -o /tmp/goose-collatz
// Run: /tmp/goose-collatz

import exception;

struct InvalidOperationException { message: u8[] }
struct Output { line: u8[] }

fn collatz(num: i32) -> i32[>..] {
    if num <= 0 {
        /* Collatz requires a positive starting value. */
        exception::throw(InvalidOperationException { message: "num must be >= 0" });
    }
    var n = num;
    var result: i32[>..] = [];
    result.push(n);
    while n > 1 {
        if n & 1 == 0 {
            n /= 2;
        } else {
            n *= 3;
            n++;
        }
        result.push(n);
    }
    return result;
}

thread_fn collatz_worker(num: i32) {
    var line: u8[>..] = [];
    format(line, num, " : ");
    fn calculate() {
        let sequence = collatz(num);
        for value, index in sequence {
            if index > 0 { line.push(','); }
            format(line, value);
        }
    }
    exception::try<InvalidOperationException>(calculate) { error =>
        format(line, "Error: ", error.message);
    };
    qput(Output { line: copy(line) });
}

fn main() {
    var workers: i64[>..] = [];
    for i: i32 in -1..11 {
        workers.push(thread_spawn(collatz_worker, i));
    }
    /*
     Print complete lines in completion order, then wait for every worker.
    */
    for worker in workers {
        let output = qget<Output>();
        print(output.line);
    }
    for worker in workers { thread_wait(worker); }
}
