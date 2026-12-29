package sdk_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/jack-work/august/sdk"
)

func Example() {
	ctx := context.Background()
	c, err := sdk.Open(sdk.Options{})
	if err != nil {
		log.Fatal(err)
	}
	ref, err := c.New(ctx, sdk.Order{Owner: "Mill Lead", Title: "The wheel stops at low water", Text: "Done when it turns through a dry week."})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := c.Claim(ctx, ref, 0); err != nil {
		var refused *sdk.Refused
		if errors.As(err, &refused) {
			for _, b := range refused.Breaks {
				fmt.Println(b.Rule, b.Say)
			}
		}
		log.Fatal(err)
	}
	if _, err := c.Close(ctx, ref, sdk.Closing{Result: "done", Proof: "log", Value: "mill/stones.log"}); err != nil {
		log.Fatal(err)
	}
}
