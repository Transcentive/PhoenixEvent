import { Navigate, Route, Routes } from "react-router-dom";
import { useSession } from "@/session";
import FoundationPage from "@/pages/FoundationPage";
import CheckEmail from "@/pages/account/CheckEmail";
import ConfirmEmail from "@/pages/account/ConfirmEmail";
import CreateAccount from "@/pages/account/CreateAccount";
import FindOrganization from "@/pages/account/FindOrganization";
import ForgotPassword from "@/pages/account/ForgotPassword";
import LoggedOut from "@/pages/account/LoggedOut";
import Login from "@/pages/account/Login";
import Logout from "@/pages/account/Logout";
import ResetPassword from "@/pages/account/ResetPassword";
import UnknownAddress from "@/pages/account/UnknownAddress";
import Members from "@/pages/organization/Members";
import NoAccess from "@/pages/organization/NoAccess";
import Officers from "@/pages/organization/Officers";
import OrgHome from "@/pages/organization/OrgHome";
import PoliciesPage from "@/pages/organization/Policies";
import CreateEventPage, { EditEventPage } from "@/pages/event/CreateEvent";
import EventPage from "@/pages/event/EventPage";
import { StationRequestsPage } from "@/pages/event/StationRequests";
import ThemePage from "@/pages/organization/ThemePage";
import { InvitationPage } from "@/pages/event/Invite";
import { ApprovalQueuePage, MyRegistrationsPage, ParticipantsPage } from "@/pages/event/Registration";
import { CreateStationPage, EditStationPage, StationPage, StationRosterPage } from "@/pages/event/Stations";
import EventBoardPage from "@/pages/event/EventBoard";
import Person from "@/pages/profile/Person";
import ProfilePage from "@/pages/profile/Profile";

/*
  What the page shows depends on the address (4A.5): the general address
  shows A1; an organization's address shows that organization's screens; any
  other address names no organization. /status is Phase 1's health check.
*/
export default function App() {
  const { address, addressError, session, restoring } = useSession();

  if (addressError) {
    return (
      <Routes>
        <Route path="/status" element={<FoundationPage />} />
        <Route path="*" element={<UnknownAddress unreachable />} />
      </Routes>
    );
  }
  if (!address || restoring) return null;

  if (address.kind === "general") {
    return (
      <Routes>
        <Route path="/status" element={<FoundationPage />} />
        <Route path="*" element={<FindOrganization />} />
      </Routes>
    );
  }
  if (address.kind === "unknown") {
    return (
      <Routes>
        <Route path="/status" element={<FoundationPage />} />
        <Route path="*" element={<UnknownAddress />} />
      </Routes>
    );
  }

  const signedIn = !!session;
  return (
    <Routes>
      <Route path="/status" element={<FoundationPage />} />
      <Route path="/" element={signedIn ? <OrgHome /> : <Navigate to="/login" replace />} />
      <Route path="/members" element={signedIn ? <Members /> : <Navigate to="/login" replace />} />
      <Route path="/officers" element={signedIn ? <Officers /> : <Navigate to="/login" replace />} />
      <Route path="/theme" element={signedIn ? <ThemePage /> : <Navigate to="/login" replace />} />
      <Route path="/policies" element={signedIn ? <PoliciesPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/new" element={signedIn ? <CreateEventPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/edit" element={signedIn ? <EditEventPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id" element={signedIn ? <EventPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/stations/new" element={signedIn ? <CreateStationPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/stations/:station" element={signedIn ? <StationPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/stations/:station/requests" element={signedIn ? <StationRequestsPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/stations/:station/roster" element={signedIn ? <StationRosterPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/stations/:station/edit" element={signedIn ? <EditStationPage /> : <Navigate to="/login" replace />} />
      <Route path="/my-registrations" element={signedIn ? <MyRegistrationsPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/registrations" element={signedIn ? <ApprovalQueuePage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/participants" element={signedIn ? <ParticipantsPage /> : <Navigate to="/login" replace />} />
      <Route path="/events/:id/board" element={signedIn ? <EventBoardPage /> : <Navigate to="/login" replace />} />
      <Route path="/login" element={signedIn ? <Navigate to="/" replace /> : <Login />} />
      <Route path="/profile" element={signedIn ? <ProfilePage /> : <Navigate to="/login" replace />} />
      <Route path="/people/:id" element={signedIn ? <Person /> : <Navigate to="/login" replace />} />
      <Route path="/invitation" element={<InvitationPage />} />
      <Route path="/register" element={<CreateAccount />} />
      <Route path="/check-email" element={<CheckEmail />} />
      <Route path="/confirm-email" element={<ConfirmEmail />} />
      <Route path="/forgot-password" element={<ForgotPassword />} />
      <Route path="/reset-password" element={<ResetPassword />} />
      <Route path="/set-password" element={<ResetPassword />} />
      <Route path="/logout" element={<Logout />} />
      <Route path="/logged-out" element={<LoggedOut />} />
      <Route path="*" element={signedIn ? <NoAccess /> : <Navigate to="/login" replace />} />
    </Routes>
  );
}
