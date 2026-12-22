package detachedctx

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

func work(context.Context) {}

func service(ctx context.Context) {
	go work(context.Background()) // want detachedctx
	go func() {
		work(context.TODO()) // want detachedctx
	}()
	go work(context.WithoutCancel(ctx))
}

func handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		go work(context.Background()) // want detachedctx
	}
}

func serve(_ http.ResponseWriter, r *http.Request) {
	work(context.Background()) // want detachedctx
}

func start(_ context.Context) { work(context.Background()) }

func root() { work(context.Background()) }
