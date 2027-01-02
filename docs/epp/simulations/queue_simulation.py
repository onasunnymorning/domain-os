"""Run with Python 3.9+ and no dependencies. All work stays in memory.

Compare bounded queues with identical total space, arrivals and processing cost.
Each stream is a separate simulated session with its own objects. A real session
can mix TLDs. Only its head command can be eligible for service in that case.
This is a queue experiment, not an EPP server, policy controller or SLA test.
"""
from collections import Counter, defaultdict, deque
from math import ceil
from random import Random

# Registrar, TLD, operation, interval between arrivals in simulated milliseconds.
# Splitting the high-volume stream into multiple session IDs would leave its
# registrar and TLD keys unchanged. Each queued item costs one millisecond.
STREAMS = {
    'A checks X': ('A', 'X', 'check', 5),
    'A renews Y': ('A', 'Y', 'renew', 20),
    'B creates X': ('B', 'X', 'create', 10),
    'C renews Y': ('C', 'Y', 'renew', 20),
}
SPACE = 240
START, END, STOP = 5000, 15000, 20000
POLICIES = ('shared', 'registrar', 'registrar+tld')


def arrivals(peak, seed):
    """Create identical, reproducible arrival sequences for all three policies."""
    rng = Random(seed)
    for t in range(STOP):
        batch = []
        for name, (_, _, _, interval) in STREAMS.items():
            if peak is not None and name == 'A checks X' and START <= t < END:
                batch.extend([name] * peak)
            elif t % interval == 0:
                batch.append(name)
        rng.shuffle(batch)
        yield t, batch


def run(policy, peak=2, seed=42):
    groups = defaultdict(dict)
    routes = {}
    for name, (reg, tld, _, _) in STREAMS.items():
        r = reg if policy != 'shared' else '*'
        k = tld if policy == 'registrar+tld' else '*'
        routes[name] = (r, k)
        groups[r].setdefault(k, deque())
    # Divide buffer space first by registrar, then by TLD within registrar.
    # Unused processing slots can be borrowed. Queue space is fixed per group.
    limits = {r: SPACE // len(groups) // len(groups[r]) for r in groups}
    assert sum(limits[r] * len(groups[r]) for r in groups) == SPACE
    registrars = deque(groups)
    tlds = {r: deque(groups[r]) for r in groups}
    offered, declined, recovery = Counter(), Counter(), Counter()
    elapsed = defaultdict(list)
    last = defaultdict(lambda: -1)
    completed = total = queued = 0
    drained_at = None

    def take():
        # Round robin among active registrars, then their active TLDs.
        for _ in range(len(registrars)):
            r = registrars[0]
            registrars.rotate(-1)
            for _ in range(len(tlds[r])):
                k = tlds[r][0]
                tlds[r].rotate(-1)
                if groups[r][k]:
                    return groups[r][k].popleft()
        raise AssertionError('Lost queued work')

    for t, batch in arrivals(peak, seed):
        for name in batch:
            total += 1
            r, k = routes[name]
            q = groups[r][k]
            if START <= t < END:
                offered[name] += 1
            if len(q) >= limits[r]:
                assert t >= START, 'Unexpected refusal before burst'
                if t < END:
                    declined[name] += 1
                else:
                    recovery[name] += 1
            else:
                q.append((name, t))
                queued += 1
        if queued:
            name, sent = take()
            queued -= 1
            completed += 1
            assert sent >= last[name], 'Session order changed'
            last[name] = sent
            if START <= sent < END:
                elapsed[name].append(t + 1 - sent)
        if t >= END and queued == 0 and drained_at is None:
            drained_at = t + 1 - END
    assert queued == 0 and completed + sum(declined.values()) + sum(recovery.values()) == total
    assert drained_at is not None
    for name in STREAMS:
        assert len(elapsed[name]) + declined[name] == offered[name]
    return elapsed, declined, offered, drained_at, recovery


def verify():
    # With modest demand, no policy should interfere. Exercise tie ordering too.
    for seed in range(10):
        for policy in POLICIES:
            assert not run(policy, peak=None, seed=seed)[1]
            _, refused, _, _, after = run(policy, seed=seed)
            if policy != 'shared':
                assert after['B creates X'] == after['C renews Y'] == 0
                assert refused['B creates X'] == refused['C renews Y'] == 0
            if policy == 'registrar+tld':
                assert refused['A renews Y'] == after['A renews Y'] == 0


if __name__ == '__main__':
    verify()
    print('Synthetic 10-second overload. P95 includes accepted work only.')
    print(f"{'Policy':<16} {'Session':<13} {'Offered':>8} {'Done':>7} {'Refused':>8} {'P95 ms':>7}")
    for mode in POLICIES:
        durations, refused, sent, drain, after = run(mode)
        for stream in STREAMS:
            times = sorted(durations[stream])
            p95 = times[ceil(.95 * len(times)) - 1] if times else '-'
            print(f'{mode:<16} {stream:<13} {sent[stream]:>8} {len(times):>7} '
                  f'{refused[stream]:>8} {p95:>7}')
        print('Additional refusals during recovery', dict(after))
        print(f'First empty queue after overload ended in {drain} simulated ms.')
