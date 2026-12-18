export type OrderStepState = "done" | "active" | "pending";

export interface TrackingStep {
  label: string;
  state: OrderStepState;
}

export interface HistoryOrder {
  id: string;
  placedOn: string;
  items: string[];
  extraCount?: number;
  deliveredOn: string;
  amount: string;
  image: string;
  imageAlt: string;
}

export const currentOrder = {
  id: "PZ20261201-001",
  placedOn: "Dec 1, 2026 • 12:45 PM",
  status: "Out for Delivery",
  estimatedDelivery: "12:55 PM",
  steps: [
    { label: "Order Placed", state: "done" },
    { label: "Preparing", state: "done" },
    { label: "On the Way", state: "active" },
    { label: "Delivered", state: "pending" },
  ] as TrackingStep[],
};

export const orderHistory: HistoryOrder[] = [
  {
    id: "PZ20261128-002",
    placedOn: "Nov 28, 2026 • 07:20 PM",
    items: ["Margherita Pizza × 1", "Garlic Bread × 1"],
    extraCount: 1,
    deliveredOn: "Nov 28, 2026 • 05:15 PM",
    amount: "₹749",
    image: "/icons/images/menu/pizza/Isolated Margherita Pizza Delight.png",
    imageAlt: "Margherita pizza",
  },
  {
    id: "PZ20261125-001",
    placedOn: "Nov 25, 2026 • 01:12 PM",
    items: ["Pepperoni Pizza × 1", "Coke × 1"],
    deliveredOn: "Nov 25, 2026 • 02:05 PM",
    amount: "₹408",
    image: "/icons/images/menu/pizza/Classic Pepperoni Pizza Cutout.png",
    imageAlt: "Pepperoni pizza",
  },
];
