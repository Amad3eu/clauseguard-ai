import { Suspense } from "react";
import { ContractView } from "@/components/ContractView";

// Com Cache Components, ler params é dado de requisição: o Suspense deixa o
// resto da página ser pré-renderizado e só este trecho esperar o id.
export default function ContractPage(props: PageProps<"/contracts/[id]">) {
  return (
    <Suspense fallback={<div className="h-64 animate-pulse rounded-xl bg-zinc-100" />}>
      <ContractById params={props.params} />
    </Suspense>
  );
}

async function ContractById({ params }: { params: PageProps<"/contracts/[id]">["params"] }) {
  const { id } = await params;
  return <ContractView id={id} />;
}
