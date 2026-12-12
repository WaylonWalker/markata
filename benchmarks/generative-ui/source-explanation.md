# Understanding exponential backoff

A retry policy increases the delay between subsequent attempts.[^1]

| Attempt | Delay (ms) |
| ---: | ---: |
| 1 | 100 |
| 2 | 200 |
| 3 | 400 |

::: md-source {data-label="Show the example source"}

```text
delay = min(maxDelay, baseDelay * 2 ** attempt)
```

:::

[^1]: [AWS Builders' Library: Timeouts, retries and backoff with jitter](https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter/).
