wrk.method = "POST"

-- Wrap the JSON in a string (using [[ ]] for easy multi-line/quoting)
wrk.body   = [[{
    "long_url": "http://example.com",
    "user_id": "45df6dd1-1556-440c-9681-72756c68550b",
    "expiration": "2027-01-01T00:00:00Z"
}]]

wrk.headers["Content-Type"] = "application/json"
