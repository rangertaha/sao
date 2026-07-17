# SAO server configuration.

# HTTP API gateway (health, readiness, CoT publish).
server {
  address = ":8080"
}

# Embedded web UI service (`sao ui`).
ui {
  address = ":8081"
}

# Embedded NATS message bus.
nats {
  host = "127.0.0.1"
  port = 4222
}

# CoT routing plugin. Every accepted event is fanned out on
# "<subject_prefix>.events.<format>" for each enabled format.
cot {
  subject_prefix = "sao.cot"
  formats        = ["xml", "json"]
}

# Plugins to run, in start order.
plugins {
  enabled = ["cot", "api"]
}
