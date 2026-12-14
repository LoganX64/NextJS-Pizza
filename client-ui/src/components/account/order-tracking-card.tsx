import { Fragment } from "react";
import { Bike, Check, Clock, MapPin } from "lucide-react";

import { Button } from "@/components/ui/button";
import { currentOrder } from "@/data/orders";
import { cn } from "@/lib/utils";

const OrderTrackingCard = () => {
  const activeIndex = currentOrder.steps.findIndex(
    (step) => step.state === "active"
  );

  return (
    <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
      <div
        aria-hidden="true"
        className="absolute inset-x-0 top-0 h-[3px] bg-gradient-to-r from-basil via-white to-primary"
      />
      <span className="inline-block rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
        Your Current Order
      </span>

      <div className="mt-4 grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.45fr)_minmax(0,0.95fr)] lg:items-center lg:gap-5">
        <div>
          <h2 className="font-display text-xl font-bold leading-tight text-foreground sm:text-2xl">
            Order{" "}
            <span className="font-manrope text-[0.95em] font-extrabold">
              #{currentOrder.id}
            </span>
          </h2>
          <p className="mt-1 text-xs text-muted-foreground sm:text-sm">
            Placed on: {currentOrder.placedOn}
          </p>
          <span className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-[#fbe4e0] px-3 py-1.5 text-xs font-extrabold text-primary">
            <Bike className="h-4 w-4" aria-hidden="true" />
            {currentOrder.status}
          </span>
        </div>

        <div className="flex items-start justify-center">
          {currentOrder.steps.map((step, index) => {
            const isDone = step.state === "done";
            const isActive = step.state === "active";
            const lineComplete = index < activeIndex;

            return (
              <Fragment key={step.label}>
                <div className="flex min-w-0 flex-1 flex-col items-center gap-2">
                  <span
                    className={cn(
                      "flex h-9 w-9 items-center justify-center rounded-full text-white shadow-sm sm:h-10 sm:w-10",
                      isDone && "bg-basil",
                      isActive && "bg-primary ring-4 ring-primary/15",
                      !isDone && !isActive && "bg-[#b9b6ae]"
                    )}
                  >
                    {isActive ? (
                      <Bike className="h-5 w-5" aria-hidden="true" />
                    ) : (
                      <Check className="h-5 w-5" aria-hidden="true" />
                    )}
                  </span>
                  <span
                    className={cn(
                      "text-center text-[10px] font-semibold leading-tight sm:text-[11px]",
                      isActive
                        ? "font-extrabold text-foreground"
                        : isDone
                          ? "text-foreground/80"
                          : "text-muted-foreground"
                    )}
                  >
                    {step.label}
                  </span>
                </div>
                {index < currentOrder.steps.length - 1 && (
                  <span
                    aria-hidden="true"
                    className={cn(
                      "mt-[18px] h-[3px] min-w-2 flex-1 rounded-full sm:mt-5",
                      lineComplete ? "bg-basil" : "bg-[#d9d5cc]"
                    )}
                  />
                )}
              </Fragment>
            );
          })}
        </div>

        <div className="flex flex-col items-start gap-3 border-t border-[#e7d5b5]/70 pt-5 lg:items-center lg:border-l lg:border-t-0 lg:pl-6 lg:pt-0">
          <div className="lg:text-center">
            <div className="flex items-center gap-2 lg:justify-center">
              <Clock className="h-5 w-5 text-foreground" aria-hidden="true" />
              <span className="text-xs font-semibold text-muted-foreground sm:text-sm">
                Estimated Delivery
              </span>
            </div>
            <p className="mt-1 font-display text-2xl font-bold italic text-basil sm:text-3xl">
              {currentOrder.estimatedDelivery}
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            className="h-auto rounded-full border-primary/60 px-5 py-2 text-xs font-bold text-primary hover:bg-primary/5 sm:text-sm"
          >
            <MapPin className="h-4 w-4" aria-hidden="true" />
            Track Order
          </Button>
        </div>
      </div>
    </section>
  );
};

export default OrderTrackingCard;
