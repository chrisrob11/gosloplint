module example.com/tests

go 1.22

require (
	example.com/pkg v0.1.0
	k8s.io/client-go v0.1.0
)

replace example.com/pkg => ./pkg

replace k8s.io/client-go => ./clientgo
