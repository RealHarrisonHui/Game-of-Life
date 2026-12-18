# Parallel & Distributed Game of Life

![Go](https://img.shields.io/badge/Go-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![AWS EC2](https://img.shields.io/badge/AWS_EC2-FF9900?style=for-the-badge&logo=amazonaws&logoColor=white)
![Concurrency](https://img.shields.io/badge/Concurrency-Goroutines_%7C_net%2Frpc-2E8B57?style=for-the-badge)

High-performance **multi-core parallel** and **AWS EC2 distributed** implementations of Conway's Game of Life in Go, engineered with lock-free double buffering, Go `net/rpc` over TCP, automated benchmarking, and `pprof`/`gctrace` bottleneck analysis.

> Built for University of Bristol **COMS20008 (Computer Systems A)** by **Harrison Hui** and **Bosco Chan**.

---

## Key Benchmark Results (512×512, 1,000 Turns)

| Implementation | Setup | Speedup | Highlights |
| :--- | :--- | :--- | :--- |
| **Stage 1: Parallel (Double Buffer)** | 16 worker goroutines (local) | **3.50× compute** (2.34× end-to-end) | Lock-free strip partitioning, zero per-turn allocations, passes `-race` |
| **Stage 2: Distributed (AWS EC2)** | 1 broker + 4 workers (`t3.micro`) | **1.90×** (9.81 s → 5.15 s) | Stateless RPC workers, halo-row exchange, concurrent `Evolve` calls |
| **Extension: Memory Strategies** | 16 threads, I/O excluded | **3.33×** vs. 2.77× / 2.05× | Double buffering cut GCs by >50% vs. per-turn heap allocation (`101` vs. `233`) |

---

## Architecture

### Stage 1 — Local Parallel Engine (`parallel/`)

A persistent pool of `T` worker goroutines owns disjoint horizontal row strips of the board. Each turn reads from a shared `src` slice and writes exclusively to its own strip in `dst`, eliminating the need for mutexes. Double buffering swaps `src` and `dst` each turn with zero heap allocations.

```mermaid
flowchart LR
    IO["IO Goroutine (PGM load/save)"] <--> D["Distributor (Game loop, barrier, buffer swap)"]
    T["2s Ticker"] --> D
    SDL["SDL / Keyboard (s, p, q)"] <--> D
    D -- "job{src, dst}" --> W1["Worker 1"]
    D -- "job{src, dst}" --> W2["Worker 2"]
    D -- "job{src, dst}" --> WT["Worker T"]
    W1 -- "changed cells" --> D
    W2 -- "changed cells" --> D
    WT -- "changed cells" --> D
```

### Stage 2 — Distributed AWS Engine (`distributed/`)

Separates the local SDL controller from a broker–worker cluster running across **5 AWS EC2 (`t3.micro`) instances** communicating via Go's `net/rpc` over TCP:
- **Controller (local):** Loads/saves PGM boards, starts runs synchronously (`Broker.Start`), then runs `Broker.Run` asynchronously via `client.Go` so keyboard commands (`s`, `p`, `q`, `k`) and 2 s alive-cell counts remain responsive mid-run.
- **Broker (AWS EC2):** Splits the board into strips plus 2 wrapped halo rows per worker, fans out `Worker.Evolve` RPC calls concurrently, joins replies in order, and uses a `sync.Mutex` + `sync.Cond` for lock-safe snapshots and zero-busy-wait pausing/stopping.
- **Workers (AWS EC2):** Stateless RPC nodes that compute the next generation of their strip (with an extension supporting multi-goroutine parallelism inside each worker via `-t`).

```mermaid
flowchart LR
    C["Local Controller (SDL, PGM I/O, Ticker)"] -- "Start / Run / Counts / Snapshot / Pause / Stop / Kill (TCP RPC)" --> B["AWS Broker (Board state, halo strips, sync.Cond)"]
    B -- "Worker.Evolve (strip + 2 halo rows)" --> W1["AWS Worker 1"]
    B -- "Worker.Evolve" --> W2["AWS Worker 2"]
    B -- "Worker.Evolve" --> W3["AWS Worker 3"]
    B -- "Worker.Evolve" --> W4["AWS Worker 4"]
```

---

## Performance & Systems Analysis

### Memory Strategy Comparison (512×512, 1,000 turns, I/O removed)

| Strategy | Directory | 1 Thread | 4 Threads | 8 Threads | 16 Threads | Speedup |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: |
| **Double Buffering** | `parallel/` | 4.96 s | 1.97 s | 1.68 s | **1.49 s** | **3.33×** |
| **Heap Allocation** | `parallel-heap-allocation/` | 4.45 s | 1.82 s | 1.68 s | 1.60 s | 2.77× |
| **Map-Reduce** | `parallel-map-reduce/` | 4.92 s | 2.50 s | 2.32 s | 2.40 s | 2.05× |

### Key Engineering Findings
- **Amdahl's Law & I/O Bounds:** Profiling (`BenchmarkIO` + `pprof`) revealed fixed serial PGM byte-by-byte I/O (`262,144` write syscalls at 512×512) accounted for 20% of 1-thread runtime and 46% at 16 threads, capping total speedup vs. the 3.50× compute speedup.
- **GC Contention:** Running `GODEBUG=gctrace=1` showed per-turn heap allocation triggered **233 GCs** on 16 threads vs. **101 GCs** for double buffering, degrading scaling past 8 threads.
- **Channel & RPC Bottlenecks:** At 16×16, per-turn channel hand-off overhead doubled turn latency (19 µs → 37 µs), while over AWS EC2 each `Evolve` RPC round trip added a ~0.6 ms latency floor (~30× local channel cost) plus ~0.5 MB/turn broker traffic at 512×512.
- **Distributed Race Fixes:** Resolved two network-latency race conditions caught on AWS (stale `Pause` overtaking `Run`, and `Pause` arriving after a short run finished) using a synchronous `Start` handshake and state-guarded broker transitions; all tests pass locally under `-race` and on AWS.

---

## Repository Structure

```text
Game-of-Life/
├── parallel/                   # Stage 1: Lock-free double-buffered worker-pool engine + benchmarks
├── parallel-heap-allocation/   # Extension: Per-turn strip allocation comparison
├── parallel-map-reduce/        # Extension: Buffered-channel map-reduce comparison
└── distributed/                # Stage 2: Broker–worker net/rpc engine (AWS EC2) + bench.sh & plot.py
    ├── broker/                 # Broker RPC server (board management, halo strips, sync.Cond)
    ├── worker/                 # Stateless worker RPC server (supports intra-worker goroutines)
    ├── stubs/                  # Shared RPC method names and request/response types
    ├── gol/                    # Local controller / distributor client & PGM I/O
    ├── sdl/                    # SDL visualisation & keyboard event loop
    └── tests/                  # Automated correctness & keyboard test suite
```

---

## Quick Start

### Prerequisites
- **Go 1.21+** (with CGO / SDL2 if running with the graphical window, or use `-headless` without SDL)
- **Python 3** (optional, for `plot.py` benchmark charts)

### 1. Run the Parallel Engine

```bash
cd parallel

# Run with 8 worker goroutines on a 512x512 board (add -headless to disable SDL window)
go run . -t 8 -w 512 -h 512 -turns 1000 -headless

# Run tests with Go's race detector
go test -race ./...
```

### 2. Run the Distributed Engine (Local or AWS EC2)

Start one or more workers (on local ports or separate EC2 instances):

```bash
cd distributed
go run ./worker -port 8081
go run ./worker -port 8082
```

Start the broker pointing to the worker addresses:

```bash
cd distributed
go run ./broker -port 8080 -workers 127.0.0.1:8081,127.0.0.1:8082
```

Run the controller against the broker:

```bash
cd distributed
go run . -broker 127.0.0.1:8080 -t 2 -w 512 -h 512 -turns 1000 -headless
```

### 3. Run Benchmarks & CPU Profiling

```bash
# Parallel benchmark (5 runs per config, saves to results/)
cd parallel
go test -run '^$' -bench BenchmarkGol -benchtime 1x -count 5

# Distributed benchmark via helper script (supports ONLY, COUNT, PROFILE=1, BENCH=IO)
cd distributed
BROKER=127.0.0.1:8080 ./bench.sh dist-local
```

### Interactive Controls

| Key | Action |
| :---: | :--- |
| `s` | Save a PGM snapshot of the current board |
| `p` | Pause / resume simulation |
| `q` | Save the current board and quit |
| `k` | *(Distributed)* Stop simulation and cleanly shut down the broker and all workers |
